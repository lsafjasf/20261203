package main

import (
	"fmt"
	"strings"
	"time"
)

type CourseInput struct {
	Name          *string  `json:"name"`
	TargetCredits *float64 `json:"targetCredits"`
	TargetHours   *int     `json:"targetHours"`
}

func (s *Service) UpdateCourse(input CourseInput) (*Course, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" {
			return nil, fmt.Errorf("%w: 课程名称不能为空", ErrInvalidInput)
		}
		s.store.Course.Name = name
	}
	if input.TargetCredits != nil {
		if *input.TargetCredits <= 0 {
			return nil, fmt.Errorf("%w: 目标学分必须大于 0", ErrInvalidInput)
		}
		s.store.Course.TargetCredits = round2(*input.TargetCredits)
	}
	if input.TargetHours != nil {
		if *input.TargetHours <= 0 {
			return nil, fmt.Errorf("%w: 目标课时必须大于 0", ErrInvalidInput)
		}
		s.store.Course.TargetHours = *input.TargetHours
	}
	s.store.Course.Status = StatusDraft
	s.store.Course.UpdatedAt = time.Now().UTC()
	s.addAuditLocked("course-updated", "更新课程目标总量或名称", s.store.Course.UpdatedAt)
	if err := s.store.Save(); err != nil {
		return nil, err
	}
	return &s.store.Course, nil
}

func (s *Service) Publish() (ValidationReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	report := ValidateCourse(s.store.Course, s.store.Objectives, s.store.Modules, chapterPointers(s.store.Chapters))
	if !report.OK {
		return report, &ValidationError{Report: report}
	}

	now := time.Now().UTC()
	s.store.Course.Status = StatusPublished
	s.store.Course.UpdatedAt = now
	version := s.createVersionLocked(fmt.Sprintf("发布版本 v%d", len(s.store.Versions)+1), "publish", now)
	s.store.Course.CurrentVersionID = version.ID
	for i := range s.store.Chapters {
		s.appendHourSnapshotLocked(&s.store.Chapters[i], "publish", version.Number, now)
	}
	s.addAuditLocked("course-published", fmt.Sprintf("课程发布成功，生成版本 v%d；学分 %.2f，课时 %d",
		version.Number, report.Totals.CreditTotal, report.Totals.HoursTotal), now)
	if err := s.store.Save(); err != nil {
		return report, err
	}
	return report, nil
}

func (s *Service) CreateVersion(label, reason string) (*CourseVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(label) == "" {
		label = "手动编排版本"
	}
	if strings.TrimSpace(reason) == "" {
		reason = "manual"
	}
	now := time.Now().UTC()
	version := s.createVersionLocked(label, reason, now)
	s.addAuditLocked("version-created", fmt.Sprintf("创建版本 v%d：%s", version.Number, label), now)
	if err := s.store.Save(); err != nil {
		return nil, err
	}
	return &version, nil
}

func (s *Service) RollbackVersion(versionID string) (*CourseVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var target *CourseVersion
	for i := range s.store.Versions {
		if s.store.Versions[i].ID == versionID {
			target = &s.store.Versions[i]
			break
		}
	}
	if target == nil {
		return nil, ErrNotFound
	}

	currentProtection := make(map[string]Chapter)
	for _, chapter := range s.store.Chapters {
		currentProtection[chapter.ID] = chapter
	}

	restoredCourse := cloneValue(target.Snapshot.Course)
	restoredObjectives := cloneValue(target.Snapshot.Objectives)
	restoredModules := cloneValue(target.Snapshot.Modules)
	restoredChapters := cloneValue(target.Snapshot.Chapters)
	for i := range restoredChapters {
		if current, ok := currentProtection[restoredChapters[i].ID]; ok {
			restoredChapters[i].Completed = current.Completed
			restoredChapters[i].Locked = current.Locked
		}
		restoredChapters[i].Affected = false
		restoredChapters[i].ImpactStatus = ImpactNone
		restoredChapters[i].ImpactNote = ""
	}

	dependencyCount := 0
	for _, chapter := range restoredChapters {
		dependencyCount += len(chapter.PrerequisiteIDs)
	}

	s.store.Course = restoredCourse
	s.store.Objectives = restoredObjectives
	s.store.Modules = restoredModules
	s.store.Chapters = restoredChapters

	now := time.Now().UTC()
	rollbackVersion := s.createVersionLocked(
		fmt.Sprintf("回滚到 v%d", target.Number),
		fmt.Sprintf("rollback:%s", target.ID),
		now,
	)
	s.store.Course.CurrentVersionID = rollbackVersion.ID
	s.addAuditLocked("version-rollback", fmt.Sprintf("回滚到版本 v%d，恢复 %d 条先修依赖；完成/锁定状态保留",
		target.Number, dependencyCount), now)
	if err := s.store.Save(); err != nil {
		return nil, err
	}
	return &rollbackVersion, nil
}
