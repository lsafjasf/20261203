package main

import "time"

func (s *Service) SeedDemo() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.store.Course.ID != "" || len(s.store.Chapters) > 0 {
		return nil
	}
	now := time.Now().UTC()

	s.store.Course = Course{
		ID:                 "course-ai-101",
		Name:               "人工智能导论 · 课程编排演示",
		TargetObjectiveIDs: []string{"obj-goal-1", "obj-goal-2", "obj-goal-3", "obj-goal-4"},
		TargetCredits:      12,
		TargetHours:        48,
		Status:             StatusDraft,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	s.store.Objectives = []Objective{
		{ID: "obj-goal-1", Code: "OBJ-01", Title: "说清课程目标与学分课时", Description: "能解释课程目标、学分、课时和先修关系如何共同约束编排。", Priority: 1, CreatedAt: now, UpdatedAt: now},
		{ID: "obj-goal-2", Code: "OBJ-02", Title: "掌握 AI 基础与先修知识", Description: "掌握数据、算法、机器学习和大模型的基础概念。", Priority: 2, CreatedAt: now, UpdatedAt: now},
		{ID: "obj-goal-3", Code: "OBJ-03", Title: "拆解必讲模块与章节顺序", Description: "能把课程目标拆解为必讲模块，并按先修关系安排章节。", Priority: 2, CreatedAt: now, UpdatedAt: now},
		{ID: "obj-goal-4", Code: "OBJ-04", Title: "完成练习项目并达到发布标准", Description: "通过练习、实验和综合项目验证学习结果，支持课程发布。", Priority: 3, CreatedAt: now, UpdatedAt: now},
	}

	s.store.Modules = []Module{
		{ID: "mod-goal-matrix", Code: "MOD-01", Name: "课程目标与能力矩阵", Required: true, DefaultHours: 4, Description: "建立目标、模块、章节和评价的映射。"},
		{ID: "mod-prereq-diagnostic", Code: "MOD-02", Name: "先修知识诊断", Required: true, DefaultHours: 2, Description: "诊断数学、编程和数据基础。"},
		{ID: "mod-core-concept", Code: "MOD-03", Name: "AI 核心概念讲授", Required: true, DefaultHours: 12, Description: "讲解机器学习、神经网络与大模型基础。"},
		{ID: "mod-case-workshop", Code: "MOD-04", Name: "案例拆解工坊", Required: true, DefaultHours: 8, Description: "通过真实案例拆解模块和教学顺序。"},
		{ID: "mod-practice-lab", Code: "MOD-05", Name: "实验与分层练习", Required: true, DefaultHours: 10, Description: "提供本地 mock 练习建议和动手实验。"},
		{ID: "mod-final-project", Code: "MOD-06", Name: "综合项目与发布评审", Required: true, DefaultHours: 6, Description: "完成课程项目、评审和发布前校验。"},
	}

	s.store.Chapters = []Chapter{
		{
			ID: "ch-01", Code: "CH-01", Title: "课程导览与学习目标",
			Summary:      "明确课程目标、学分课时总量和先修关系。",
			ObjectiveIDs: []string{"obj-goal-1"}, ModuleIDs: []string{"mod-goal-matrix", "mod-prereq-diagnostic"},
			Credits: 2, Hours: 8, PrerequisiteIDs: []string{}, Completed: true,
		},
		{
			ID: "ch-02", Code: "CH-02", Title: "先修基础诊断与补齐",
			Summary:      "诊断编程、数学和数据基础，并补齐后续章节所需能力。",
			ObjectiveIDs: []string{"obj-goal-2"}, ModuleIDs: []string{"mod-prereq-diagnostic", "mod-core-concept"},
			Credits: 2, Hours: 8, PrerequisiteIDs: []string{"ch-01"}, Locked: true,
		},
		{
			ID: "ch-03", Code: "CH-03", Title: "AI 核心概念",
			Summary:      "理解机器学习、神经网络、训练评估和大模型基本原理。",
			ObjectiveIDs: []string{"obj-goal-2", "obj-goal-3"}, ModuleIDs: []string{"mod-core-concept"},
			Credits: 2, Hours: 8, PrerequisiteIDs: []string{"ch-02"},
		},
		{
			ID: "ch-04", Code: "CH-04", Title: "必讲模块与案例拆解",
			Summary:      "把目标映射到必讲模块，并用案例确定章节重点。",
			ObjectiveIDs: []string{"obj-goal-3", "obj-goal-4"}, ModuleIDs: []string{"mod-core-concept", "mod-case-workshop"},
			Credits: 2, Hours: 8, PrerequisiteIDs: []string{"ch-03"},
		},
		{
			ID: "ch-05", Code: "CH-05", Title: "实验工坊与练习",
			Summary:      "完成分层练习和实验，本地 mock 给出练习建议。",
			ObjectiveIDs: []string{"obj-goal-4"}, ModuleIDs: []string{"mod-case-workshop", "mod-practice-lab"},
			Credits: 2, Hours: 8, PrerequisiteIDs: []string{"ch-04"},
		},
		{
			ID: "ch-06", Code: "CH-06", Title: "综合项目与课程发布",
			Summary:      "整合全部模块完成项目，通过约束校验后发布课程版本。",
			ObjectiveIDs: []string{"obj-goal-4"}, ModuleIDs: []string{"mod-practice-lab", "mod-final-project"},
			Credits: 2, Hours: 8, PrerequisiteIDs: []string{"ch-05"},
		},
	}

	order := MockChapterOrder(chapterPointers(s.store.Chapters))
	objectiveMap := objectiveIndex(s.store.Objectives)
	moduleMap := moduleIndex(s.store.Modules)
	for rank, id := range order {
		chapter, ok := findChapter(s.store.Chapters, id)
		if !ok {
			continue
		}
		chapter.Order = rank + 1
		chapter.MockOrder = rank + 1
		chapter.ExerciseSuggestions = MockExerciseSuggestions(chapter, objectiveMap, moduleMap)
		chapter.CreatedAt = now
		chapter.UpdatedAt = now
	}

	s.store.LegacyPaths = []LegacyPath{
		{ID: "legacy-01", OldPath: "/legacy/ai101/unit-01", NewPath: ChapterPath("CH-01"), ChapterID: "ch-01", ChapterCode: "CH-01", Reason: "legacy-import", CreatedAt: now},
		{ID: "legacy-02", OldPath: "/legacy/ai101/unit-02", NewPath: ChapterPath("CH-02"), ChapterID: "ch-02", ChapterCode: "CH-02", Reason: "legacy-import", CreatedAt: now},
		{ID: "legacy-03", OldPath: "/courses/ai-intro/units/06-final", NewPath: ChapterPath("CH-06"), ChapterID: "ch-06", ChapterCode: "CH-06", Reason: "path-migration", CreatedAt: now},
	}

	version := s.createVersionLocked("初始可发布基线", "seed", now)
	s.store.Course.CurrentVersionID = version.ID
	for i := range s.store.Chapters {
		s.appendHourSnapshotLocked(&s.store.Chapters[i], "seed-baseline", version.Number, now)
	}
	s.addAuditLocked("seed-demo", "写入演示课程、必讲模块、课时快照、旧路径和初始版本", now)
	return s.store.Save()
}
