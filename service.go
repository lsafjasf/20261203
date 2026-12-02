package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound   = errors.New("资源不存在")
	ErrProtected  = errors.New("章节已完成或已人工锁定，自动方案不能覆盖；请先解锁或重新打开")
	ErrCycleBlock = errors.New("先修关系存在循环依赖")
)

type ValidationError struct {
	Report ValidationReport `json:"validation"`
}

func (e *ValidationError) Error() string {
	for _, issue := range e.Report.Issues {
		if issue.Code == "cycle_detected" {
			return issue.Message
		}
	}
	if len(e.Report.Issues) > 0 {
		return e.Report.Issues[0].Message
	}
	return "课程编排校验未通过"
}

type Service struct {
	store *Store
	mu    sync.Mutex
	seq   int
}

func NewService(store *Store) *Service {
	return &Service{store: store}
}

func (s *Service) newID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), s.seq)
}

func cloneValue[T any](input T) T {
	var output T
	data, err := json.Marshal(input)
	if err != nil {
		return output
	}
	_ = json.Unmarshal(data, &output)
	return output
}

func chapterPointers(chapters []Chapter) []*Chapter {
	out := make([]*Chapter, len(chapters))
	for i := range chapters {
		out[i] = &chapters[i]
	}
	return out
}

func findChapter(chapters []Chapter, id string) (*Chapter, bool) {
	for i := range chapters {
		if chapters[i].ID == id {
			return &chapters[i], true
		}
	}
	return nil, false
}

func findObjective(objectives []Objective, id string) (Objective, bool) {
	for _, objective := range objectives {
		if objective.ID == id {
			return objective, true
		}
	}
	return Objective{}, false
}

func (s *Service) addAuditLocked(action, detail string, now time.Time) {
	s.store.AuditEvents = append(s.store.AuditEvents, AuditEvent{
		ID:        s.newID("audit"),
		Action:    action,
		Detail:    detail,
		CreatedAt: now,
	})
}

func (s *Service) totalAmountsLocked() (float64, int) {
	credits := 0.0
	hours := 0
	for _, chapter := range s.store.Chapters {
		credits += chapter.Credits
		hours += chapter.Hours
	}
	return round2(credits), hours
}

func (s *Service) appendHourSnapshotLocked(chapter *Chapter, reason string, versionNumber int, now time.Time) {
	totalCredits, totalHours := s.totalAmountsLocked()
	s.store.HourSnapshots = append(s.store.HourSnapshots, HourSnapshot{
		ID:                 s.newID("hs"),
		ChapterID:          chapter.ID,
		ChapterCode:        chapter.Code,
		ChapterTitle:       chapter.Title,
		Hours:              chapter.Hours,
		Credits:            chapter.Credits,
		CourseTotalHours:   totalHours,
		CourseTotalCredits: totalCredits,
		VersionNumber:      versionNumber,
		Reason:             reason,
		CreatedAt:          now,
	})
}

func (s *Service) createVersionLocked(label, reason string, now time.Time) CourseVersion {
	version := CourseVersion{
		ID:        s.newID("ver"),
		Number:    len(s.store.Versions) + 1,
		Label:     label,
		Reason:    reason,
		CreatedAt: now,
		Snapshot: CourseSnapshot{
			Course:     cloneValue(s.store.Course),
			Objectives: cloneValue(s.store.Objectives),
			Modules:    cloneValue(s.store.Modules),
			Chapters:   cloneValue(s.store.Chapters),
		},
	}
	s.store.Versions = append(s.store.Versions, version)
	return version
}

func (s *Service) GetState() State {
	s.mu.Lock()
	defer s.mu.Unlock()

	report := ValidateCourse(s.store.Course, s.store.Objectives, s.store.Modules, chapterPointers(s.store.Chapters))
	state := State{
		Course:          cloneValue(s.store.Course),
		Objectives:      cloneValue(s.store.Objectives),
		Modules:         cloneValue(s.store.Modules),
		Chapters:        cloneValue(s.store.Chapters),
		Validation:      report,
		Versions:        cloneValue(s.store.Versions),
		HourSnapshots:   cloneValue(s.store.HourSnapshots),
		LegacyPaths:     cloneValue(s.store.LegacyPaths),
		AuditEvents:     cloneValue(s.store.AuditEvents),
		RecomputeReport: cloneValue(s.store.LastReport),
	}
	return state
}

func sortedUniqueIDs(ids []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func (s *Service) RecomputeObjectives(objectiveIDs []string, reason string) (*RecomputeReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := sortedUniqueIDs(objectiveIDs)
	for _, id := range ids {
		if _, ok := findObjective(s.store.Objectives, id); !ok {
			return nil, ErrNotFound
		}
	}
	now := time.Now().UTC()
	report := s.recomputeAffectedLocked(ids, reason, now)
	s.addAuditLocked("objective-recompute", fmt.Sprintf("目标变化重算：受影响 %d，重算 %d，保护跳过 %d",
		len(report.AffectedChapterIDs), len(report.RecomputedIDs), len(report.SkippedProtectedIDs)), now)
	if err := s.store.Save(); err != nil {
		return nil, err
	}
	return &report, nil
}

func (s *Service) SetCourseObjectives(objectiveIDs []string) (*RecomputeReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := sortedUniqueIDs(objectiveIDs)
	for _, id := range ids {
		if _, ok := findObjective(s.store.Objectives, id); !ok {
			return nil, ErrNotFound
		}
	}

	oldSet := make(map[string]bool, len(s.store.Course.TargetObjectiveIDs))
	for _, id := range s.store.Course.TargetObjectiveIDs {
		oldSet[id] = true
	}
	newSet := make(map[string]bool, len(ids))
	changed := make([]string, 0)
	for _, id := range ids {
		newSet[id] = true
		if !oldSet[id] {
			changed = append(changed, id)
		}
	}
	for id := range oldSet {
		if !newSet[id] {
			changed = append(changed, id)
		}
	}
	sort.Strings(changed)

	now := time.Now().UTC()
	s.store.Course.TargetObjectiveIDs = ids
	s.store.Course.Status = StatusDraft
	s.store.Course.UpdatedAt = now
	report := s.recomputeAffectedLocked(changed, "course-objective-change", now)
	s.addAuditLocked("course-objectives-changed", fmt.Sprintf("课程目标集合更新为 %d 项；变化目标 %s", len(ids), strings.Join(changed, ",")), now)
	if err := s.store.Save(); err != nil {
		return nil, err
	}
	return &report, nil
}

func (s *Service) recomputeAffectedLocked(changedObjectiveIDs []string, reason string, now time.Time) RecomputeReport {
	changedSet := make(map[string]bool, len(changedObjectiveIDs))
	for _, id := range changedObjectiveIDs {
		changedSet[id] = true
	}
	chapters := chapterPointers(s.store.Chapters)
	affectedSet := AffectedClosure(chapters, changedSet)
	mockOrder := MockChapterOrder(chapters)
	mockRank := make(map[string]int, len(mockOrder))
	for index, id := range mockOrder {
		mockRank[id] = index + 1
	}
	objectives := objectiveIndex(s.store.Objectives)
	modules := moduleIndex(s.store.Modules)
	versionNumber := len(s.store.Versions)

	report := RecomputeReport{
		Reason:              reason,
		ChangedObjectiveIDs: sortedUniqueIDs(changedObjectiveIDs),
		AffectedChapterIDs:  sortedStringSet(affectedSet),
		RecomputedIDs:       []string{},
		SkippedProtectedIDs: []string{},
	}

	for i := range s.store.Chapters {
		chapter := &s.store.Chapters[i]
		if !affectedSet[chapter.ID] {
			report.UnaffectedCount++
			continue
		}
		if chapter.Completed || chapter.Locked {
			report.SkippedProtectedIDs = append(report.SkippedProtectedIDs, chapter.ID)
			continue
		}

		chapter.ExerciseSuggestions = MockExerciseSuggestions(chapter, objectives, modules)
		if rank, ok := mockRank[chapter.ID]; ok {
			chapter.MockOrder = rank
		}
		recomputedAt := now
		chapter.RecomputedAt = &recomputedAt
		chapter.Affected = false
		chapter.ImpactStatus = ImpactRecomputed
		chapter.ImpactNote = fmt.Sprintf("因目标变化重算练习建议与 Mock 顺序（%s）", reason)
		chapter.UpdatedAt = now
		report.RecomputedIDs = append(report.RecomputedIDs, chapter.ID)
		s.appendHourSnapshotLocked(chapter, reason, versionNumber, now)
	}
	sort.Strings(report.RecomputedIDs)
	sort.Strings(report.SkippedProtectedIDs)
	s.store.LastReport = &report
	return report
}

func sortedStringSet(values map[string]bool) []string {
	out := make([]string, 0, len(values))
	for value := range values {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}
