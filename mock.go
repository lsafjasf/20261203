package main

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
)

func mockHash(parts ...string) uint32 {
	hasher := fnv.New32a()
	_, _ = hasher.Write([]byte(strings.Join(parts, "|")))
	return hasher.Sum32()
}

func MockChapterOrder(chapters []*Chapter) []string {
	byID := chapterIndex(chapters)
	dependents := make(map[string][]string)
	remaining := make(map[string]int)
	depth := make(map[string]int)

	for _, chapter := range chapters {
		remaining[chapter.ID] = 0
		depth[chapter.ID] = 1
		for _, prerequisiteID := range chapter.PrerequisiteIDs {
			if _, ok := byID[prerequisiteID]; ok {
				remaining[chapter.ID]++
				dependents[prerequisiteID] = append(dependents[prerequisiteID], chapter.ID)
			}
		}
	}

	chosen := make(map[string]bool)
	order := make([]string, 0, len(chapters))
	for len(order) < len(chapters) {
		ready := make([]*Chapter, 0)
		for _, chapter := range chapters {
			if !chosen[chapter.ID] && remaining[chapter.ID] == 0 {
				ready = append(ready, chapter)
			}
		}
		if len(ready) == 0 {
			break
		}
		sort.SliceStable(ready, func(i, j int) bool {
			if depth[ready[i].ID] != depth[ready[j].ID] {
				return depth[ready[i].ID] < depth[ready[j].ID]
			}
			if ready[i].Order != ready[j].Order {
				return ready[i].Order < ready[j].Order
			}
			return ready[i].Code < ready[j].Code
		})

		next := ready[0]
		chosen[next.ID] = true
		order = append(order, next.ID)
		for _, dependentID := range dependents[next.ID] {
			if chosen[dependentID] {
				continue
			}
			remaining[dependentID]--
			if depth[next.ID]+1 > depth[dependentID] {
				depth[dependentID] = depth[next.ID] + 1
			}
		}
	}
	return order
}

func MockExerciseSuggestions(chapter *Chapter, objectives map[string]Objective, modules map[string]Module) []ExerciseSuggestion {
	objectiveTitles := make([]string, 0, len(chapter.ObjectiveIDs))
	for _, objectiveID := range chapter.ObjectiveIDs {
		if objective, ok := objectives[objectiveID]; ok {
			objectiveTitles = append(objectiveTitles, objective.Title)
		}
	}
	sort.Strings(objectiveTitles)
	moduleNames := make([]string, 0, len(chapter.ModuleIDs))
	var requiredModule *Module
	for _, moduleID := range chapter.ModuleIDs {
		module, ok := modules[moduleID]
		if !ok {
			continue
		}
		moduleNames = append(moduleNames, module.Name)
		if module.Required && requiredModule == nil {
			moduleCopy := module
			requiredModule = &moduleCopy
		}
	}
	sort.Strings(moduleNames)

	seed := chapter.ID + "|" + strings.Join(objectiveTitles, ",") + "|" + strings.Join(moduleNames, ",")
	h := mockHash(seed)
	goalText := strings.Join(objectiveTitles, "、")
	if goalText == "" {
		goalText = chapter.Title
	}

	suggestions := []ExerciseSuggestion{
		{
			ID:               fmt.Sprintf("ex-%s-diagnostic", chapter.ID),
			Title:            fmt.Sprintf("「%s」目标诊断练习", chapter.Title),
			Kind:             "diagnostic",
			EstimatedMinutes: 10 + int(h%15),
			MockReason:       fmt.Sprintf("围绕课程目标「%s」生成前置诊断，用于确认起点。", goalText),
			Source:           JSONSourceMock,
		},
	}

	if requiredModule != nil {
		minutes := 20 + int(h%40)
		suggestions = append(suggestions, ExerciseSuggestion{
			ID:               fmt.Sprintf("ex-%s-module", chapter.ID),
			Title:            fmt.Sprintf("必讲模块实操：%s", requiredModule.Name),
			Kind:             "practice",
			EstimatedMinutes: minutes,
			MockReason:       fmt.Sprintf("章节引用必讲模块「%s」，按其默认 %d 课时压缩为可课堂完成的实操。", requiredModule.Name, requiredModule.DefaultHours),
			Source:           JSONSourceMock,
		})
	} else if len(moduleNames) > 0 {
		suggestions = append(suggestions, ExerciseSuggestion{
			ID:               fmt.Sprintf("ex-%s-module", chapter.ID),
			Title:            fmt.Sprintf("模块串联练习：%s", moduleNames[0]),
			Kind:             "practice",
			EstimatedMinutes: 20 + int(h%35),
			MockReason:       "根据章节引用模块生成串联练习，覆盖模块关键动作。",
			Source:           JSONSourceMock,
		})
	}

	suggestions = append(suggestions, ExerciseSuggestion{
		ID:               fmt.Sprintf("ex-%s-integrated", chapter.ID),
		Title:            fmt.Sprintf("综合任务：%s 章节产出", chapter.Title),
		Kind:             "project",
		EstimatedMinutes: 25 + int(h%30) + chapter.Hours*2,
		MockReason:       fmt.Sprintf("结合 %d 课时与目标「%s」生成可提交、可评审的章节产出。", chapter.Hours, goalText),
		Source:           JSONSourceMock,
	})
	return suggestions
}

func MockOrderReport(chapters []*Chapter) []string {
	return MockChapterOrder(chapters)
}
