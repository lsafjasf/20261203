package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var ErrInvalidInput = errors.New("请求参数无效")

type ObjectiveInput struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Priority    int    `json:"priority"`
}

type ChapterInput struct {
	Code            *string   `json:"code"`
	Title           *string   `json:"title"`
	Summary         *string   `json:"summary"`
	ObjectiveIDs    *[]string `json:"objectiveIds"`
	ModuleIDs       *[]string `json:"moduleIds"`
	Credits         *float64  `json:"credits"`
	Hours           *int      `json:"hours"`
	PrerequisiteIDs *[]string `json:"prerequisiteIds"`
}

func ChapterPath(code string) string {
	return "/chapters/" + strings.TrimSpace(code)
}

func (s *Service) UpsertObjective(input ObjectiveInput) (*Objective, *RecomputeReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	input.Code = strings.TrimSpace(input.Code)
	input.Title = strings.TrimSpace(input.Title)
	if input.Code == "" || input.Title == "" {
		return nil, nil, fmt.Errorf("%w: 目标编码和名称不能为空", ErrInvalidInput)
	}
	now := time.Now().UTC()

	if input.ID == "" {
		objective := Objective{
			ID:          s.newID("obj"),
			Code:        input.Code,
			Title:       input.Title,
			Description: strings.TrimSpace(input.Description),
			Priority:    input.Priority,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		s.store.Objectives = append(s.store.Objectives, objective)
		report := s.recomputeAffectedLocked([]string{objective.ID}, "objective-created", now)
		s.addAuditLocked("objective-created", fmt.Sprintf("新增课程目标 %s（%s）", objective.Code, objective.Title), now)
		if err := s.store.Save(); err != nil {
			return nil, nil, err
		}
		return &objective, &report, nil
	}

	objective, ok := findObjective(s.store.Objectives, input.ID)
	if !ok {
		return nil, nil, ErrNotFound
	}
	for i := range s.store.Objectives {
		if s.store.Objectives[i].ID == input.ID {
			s.store.Objectives[i].Code = input.Code
			s.store.Objectives[i].Title = input.Title
			s.store.Objectives[i].Description = strings.TrimSpace(input.Description)
			s.store.Objectives[i].Priority = input.Priority
			s.store.Objectives[i].UpdatedAt = now
			objective = s.store.Objectives[i]
		}
	}
	report := s.recomputeAffectedLocked([]string{objective.ID}, "objective-updated", now)
	s.addAuditLocked("objective-updated", fmt.Sprintf("更新课程目标 %s（%s），增量重算受影响章节", objective.Code, objective.Title), now)
	if err := s.store.Save(); err != nil {
		return nil, nil, err
	}
	return &objective, &report, nil
}

func (s *Service) CreateChapter(input ChapterInput) (*Chapter, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	code := ""
	title := ""
	if input.Code != nil {
		code = strings.TrimSpace(*input.Code)
	}
	if input.Title != nil {
		title = strings.TrimSpace(*input.Title)
	}
	if code == "" || title == "" {
		return nil, fmt.Errorf("%w: 章节编码和名称不能为空", ErrInvalidInput)
	}
	for _, chapter := range s.store.Chapters {
		if chapter.Code == code {
			return nil, fmt.Errorf("%w: 章节编码已存在: %s", ErrInvalidInput, code)
		}
	}

	now := time.Now().UTC()
	chapter := Chapter{
		ID:                  s.newID("ch"),
		Code:                code,
		Title:               title,
		Summary:             stringValue(input.Summary),
		ObjectiveIDs:        normalizedIDSlice(input.ObjectiveIDs),
		ModuleIDs:           normalizedIDSlice(input.ModuleIDs),
		PrerequisiteIDs:     normalizedIDSlice(input.PrerequisiteIDs),
		Credits:             2,
		Hours:               8,
		Order:               len(s.store.Chapters) + 1,
		ExerciseSuggestions: []ExerciseSuggestion{},
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	if input.Credits != nil && *input.Credits > 0 {
		chapter.Credits = round2(*input.Credits)
	}
	if input.Hours != nil && *input.Hours > 0 {
		chapter.Hours = *input.Hours
	}
	if err := s.validateChapterReferencesLocked(&chapter); err != nil {
		return nil, err
	}
	chapter.ExerciseSuggestions = MockExerciseSuggestions(&chapter, objectiveIndex(s.store.Objectives), moduleIndex(s.store.Modules))
	s.store.Chapters = append(s.store.Chapters, chapter)
	s.store.Course.Status = StatusDraft
	s.store.Course.UpdatedAt = now
	s.appendHourSnapshotLocked(&chapter, "chapter-created", len(s.store.Versions), now)
	s.addAuditLocked("chapter-created", fmt.Sprintf("新增章节 %s（%s）", chapter.Code, chapter.Title), now)
	if err := s.store.Save(); err != nil {
		return nil, err
	}
	return &chapter, nil
}

func (s *Service) UpdateChapter(id string, input ChapterInput) (*Chapter, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	index := -1
	for i := range s.store.Chapters {
		if s.store.Chapters[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		return nil, ErrNotFound
	}
	chapter := &s.store.Chapters[index]
	if chapter.Completed || chapter.Locked {
		return nil, ErrProtected
	}

	oldCode := chapter.Code
	if input.Code != nil {
		code := strings.TrimSpace(*input.Code)
		if code == "" {
			return nil, fmt.Errorf("%w: 章节编码不能为空", ErrInvalidInput)
		}
		for i := range s.store.Chapters {
			if i != index && s.store.Chapters[i].Code == code {
				return nil, fmt.Errorf("%w: 章节编码已存在: %s", ErrInvalidInput, code)
			}
		}
		chapter.Code = code
	}
	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if title == "" {
			return nil, fmt.Errorf("%w: 章节名称不能为空", ErrInvalidInput)
		}
		chapter.Title = title
	}
	if input.Summary != nil {
		chapter.Summary = strings.TrimSpace(*input.Summary)
	}
	if input.ObjectiveIDs != nil {
		chapter.ObjectiveIDs = sortedUniqueIDs(*input.ObjectiveIDs)
	}
	if input.ModuleIDs != nil {
		chapter.ModuleIDs = sortedUniqueIDs(*input.ModuleIDs)
	}
	if input.PrerequisiteIDs != nil {
		chapter.PrerequisiteIDs = sortedUniqueIDs(*input.PrerequisiteIDs)
	}
	if input.Credits != nil {
		if *input.Credits <= 0 {
			return nil, fmt.Errorf("%w: 学分必须大于 0", ErrInvalidInput)
		}
		chapter.Credits = round2(*input.Credits)
	}
	if input.Hours != nil {
		if *input.Hours <= 0 {
			return nil, fmt.Errorf("%w: 课时必须大于 0", ErrInvalidInput)
		}
		chapter.Hours = *input.Hours
	}
	if err := s.validateChapterReferencesLocked(chapter); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	if oldCode != chapter.Code {
		s.store.LegacyPaths = append(s.store.LegacyPaths, LegacyPath{
			ID:          s.newID("legacy"),
			OldPath:     ChapterPath(oldCode),
			NewPath:     ChapterPath(chapter.Code),
			ChapterID:   chapter.ID,
			ChapterCode: chapter.Code,
			Reason:      "chapter-code-rename",
			CreatedAt:   now,
		})
	}
	if input.Credits != nil || input.Hours != nil {
		s.appendHourSnapshotLocked(chapter, "chapter-hours-update", len(s.store.Versions), now)
	}
	chapter.UpdatedAt = now
	s.store.Course.Status = StatusDraft
	s.store.Course.UpdatedAt = now
	s.addAuditLocked("chapter-updated", fmt.Sprintf("更新章节 %s（%s）", chapter.Code, chapter.Title), now)
	if err := s.store.Save(); err != nil {
		return nil, err
	}
	return chapter, nil
}

func (s *Service) SetChapterLock(id string, locked bool) (*Chapter, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	chapter, ok := findChapter(s.store.Chapters, id)
	if !ok {
		return nil, ErrNotFound
	}
	chapter.Locked = locked
	chapter.UpdatedAt = time.Now().UTC()
	action := "chapter-locked"
	detail := "人工锁定章节，自动重算将跳过"
	if !locked {
		action = "chapter-unlocked"
		detail = "解除人工锁定"
	}
	s.addAuditLocked(action, fmt.Sprintf("%s：%s", chapter.Title, detail), chapter.UpdatedAt)
	if err := s.store.Save(); err != nil {
		return nil, err
	}
	return chapter, nil
}

func (s *Service) SetChapterCompleted(id string, completed bool) (*Chapter, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	chapter, ok := findChapter(s.store.Chapters, id)
	if !ok {
		return nil, ErrNotFound
	}
	chapter.Completed = completed
	chapter.UpdatedAt = time.Now().UTC()
	action := "chapter-completed"
	detail := "标记章节已完成，新方案不得覆盖"
	if !completed {
		action = "chapter-reopened"
		detail = "重新打开已完成章节"
	}
	s.addAuditLocked(action, fmt.Sprintf("%s：%s", chapter.Title, detail), chapter.UpdatedAt)
	if err := s.store.Save(); err != nil {
		return nil, err
	}
	return chapter, nil
}

func (s *Service) MoveChapter(id, direction string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ordered := append([]Chapter(nil), s.store.Chapters...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Order != ordered[j].Order {
			return ordered[i].Order < ordered[j].Order
		}
		return ordered[i].ID < ordered[j].ID
	})
	position := -1
	for i, chapter := range ordered {
		if chapter.ID == id {
			position = i
			break
		}
	}
	if position < 0 {
		return ErrNotFound
	}
	if ordered[position].Completed || ordered[position].Locked {
		return ErrProtected
	}
	if direction == "up" && position > 0 {
		ordered[position], ordered[position-1] = ordered[position-1], ordered[position]
	} else if direction == "down" && position < len(ordered)-1 {
		ordered[position], ordered[position+1] = ordered[position+1], ordered[position]
	} else {
		return nil
	}
	for rank, moved := range ordered {
		for i := range s.store.Chapters {
			if s.store.Chapters[i].ID == moved.ID {
				s.store.Chapters[i].Order = rank + 1
				s.store.Chapters[i].UpdatedAt = time.Now().UTC()
			}
		}
	}
	s.addAuditLocked("chapter-moved", fmt.Sprintf("手动调整章节顺序：%s", id), time.Now().UTC())
	return s.store.Save()
}

func (s *Service) GenerateMockOrder() ([]string, ValidationReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pointers := chapterPointers(s.store.Chapters)
	report := ValidateCourse(s.store.Course, s.store.Objectives, s.store.Modules, pointers)
	if !report.OK {
		return nil, report, &ValidationError{Report: report}
	}
	order := MockChapterOrder(pointers)
	rank := make(map[string]int, len(order))
	for i, id := range order {
		rank[id] = i + 1
	}
	for i := range s.store.Chapters {
		chapter := &s.store.Chapters[i]
		if chapter.Completed || chapter.Locked {
			continue
		}
		if value, ok := rank[chapter.ID]; ok {
			s.store.Chapters[i].MockOrder = value
		}
	}
	s.addAuditLocked("mock-order-generated", fmt.Sprintf("本地 mock 生成 %d 个章节的推荐顺序", len(order)), time.Now().UTC())
	if err := s.store.Save(); err != nil {
		return nil, report, err
	}
	return order, report, nil
}

func (s *Service) ResolveLegacyPath(oldPath string) (LegacyPath, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	oldPath = strings.TrimSpace(oldPath)
	for _, path := range s.store.LegacyPaths {
		if path.OldPath == oldPath {
			return cloneValue(path), true
		}
	}
	return LegacyPath{}, false
}

func (s *Service) validateChapterReferencesLocked(chapter *Chapter) error {
	for _, id := range chapter.ObjectiveIDs {
		if _, ok := findObjective(s.store.Objectives, id); !ok {
			return fmt.Errorf("%w: 目标不存在: %s", ErrInvalidInput, id)
		}
	}
	moduleSet := make(map[string]bool)
	for _, module := range s.store.Modules {
		moduleSet[module.ID] = true
	}
	for _, id := range chapter.ModuleIDs {
		if !moduleSet[id] {
			return fmt.Errorf("%w: 模块不存在: %s", ErrInvalidInput, id)
		}
	}
	chapterSet := make(map[string]bool)
	for _, item := range s.store.Chapters {
		chapterSet[item.ID] = true
	}
	if chapterSet[chapter.ID] {
		chapterSet[chapter.ID] = true
	}
	for _, id := range chapter.PrerequisiteIDs {
		if id == chapter.ID {
			return fmt.Errorf("%w: 章节不能先修自身", ErrInvalidInput)
		}
		if !chapterSet[id] {
			return fmt.Errorf("%w: 先修章节不存在: %s", ErrInvalidInput, id)
		}
	}
	return nil
}

func normalizedIDSlice(input *[]string) []string {
	if input == nil {
		return []string{}
	}
	return sortedUniqueIDs(*input)
}

func stringValue(input *string) string {
	if input == nil {
		return ""
	}
	return strings.TrimSpace(*input)
}

var _ = sort.Strings
