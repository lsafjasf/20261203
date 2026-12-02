package main

import (
	"math"
	"sort"
	"strconv"
)

func chapterIndex(chapters []*Chapter) map[string]*Chapter {
	out := make(map[string]*Chapter, len(chapters))
	for _, chapter := range chapters {
		out[chapter.ID] = chapter
	}
	return out
}

func objectiveIndex(objectives []Objective) map[string]Objective {
	out := make(map[string]Objective, len(objectives))
	for _, objective := range objectives {
		out[objective.ID] = objective
	}
	return out
}

func moduleIndex(modules []Module) map[string]Module {
	out := make(map[string]Module, len(modules))
	for _, module := range modules {
		out[module.ID] = module
	}
	return out
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

func DetectCycle(chapters []*Chapter) []string {
	byID := chapterIndex(chapters)
	adjacency := make(map[string][]string)
	for _, chapter := range chapters {
		for _, prerequisiteID := range chapter.PrerequisiteIDs {
			if _, ok := byID[prerequisiteID]; ok {
				adjacency[prerequisiteID] = append(adjacency[prerequisiteID], chapter.ID)
			}
		}
	}

	ids := make([]string, 0, len(chapters))
	for _, chapter := range chapters {
		ids = append(ids, chapter.ID)
	}
	sort.Strings(ids)

	color := make(map[string]int, len(ids))
	stack := make([]string, 0, len(ids))
	stackPosition := make(map[string]int, len(ids))
	var cycle []string

	var visit func(string) bool
	visit = func(id string) bool {
		color[id] = 1
		stackPosition[id] = len(stack)
		stack = append(stack, id)

		nextIDs := append([]string(nil), adjacency[id]...)
		sort.Strings(nextIDs)
		for _, nextID := range nextIDs {
			switch color[nextID] {
			case 0:
				if visit(nextID) {
					return true
				}
			case 1:
				start := stackPosition[nextID]
				cycle = append([]string(nil), stack[start:]...)
				return true
			}
		}

		stack = stack[:len(stack)-1]
		delete(stackPosition, id)
		color[id] = 2
		return false
	}

	for _, id := range ids {
		if color[id] == 0 && visit(id) {
			return cycle
		}
	}
	return nil
}

func AffectedClosure(chapters []*Chapter, changedObjectiveIDs map[string]bool) map[string]bool {
	affected := make(map[string]bool)
	dependents := make(map[string][]string)
	byID := chapterIndex(chapters)

	for _, chapter := range chapters {
		for _, objectiveID := range chapter.ObjectiveIDs {
			if changedObjectiveIDs[objectiveID] {
				affected[chapter.ID] = true
			}
		}
		for _, prerequisiteID := range chapter.PrerequisiteIDs {
			if _, ok := byID[prerequisiteID]; ok {
				dependents[prerequisiteID] = append(dependents[prerequisiteID], chapter.ID)
			}
		}
	}

	queue := make([]string, 0, len(affected))
	for id := range affected {
		queue = append(queue, id)
	}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, dependentID := range dependents[current] {
			if !affected[dependentID] {
				affected[dependentID] = true
				queue = append(queue, dependentID)
			}
		}
	}
	return affected
}

func ValidateCourse(course Course, objectives []Objective, modules []Module, chapters []*Chapter) ValidationReport {
	report := ValidationReport{Issues: []ValidationIssue{}, Cycles: [][]string{}}
	objByID := objectiveIndex(objectives)
	modByID := moduleIndex(modules)
	chByID := chapterIndex(chapters)

	totals := Totals{TargetGoals: len(course.TargetObjectiveIDs)}
	coveredObjectives := make(map[string]bool)
	referencedModules := make(map[string]bool)

	for _, chapter := range chapters {
		totals.ChapterCount++
		totals.CreditTotal = round2(totals.CreditTotal + chapter.Credits)
		totals.HoursTotal += chapter.Hours

		if chapter.Code == "" || chapter.Title == "" {
			report.Issues = append(report.Issues, ValidationIssue{
				Code: "chapter_invalid", Severity: "error", ChapterID: chapter.ID,
				Message: "章节编码和名称不能为空",
			})
		}
		if chapter.Credits <= 0 || chapter.Hours <= 0 {
			report.Issues = append(report.Issues, ValidationIssue{
				Code: "chapter_amount_invalid", Severity: "error", ChapterID: chapter.ID,
				Message: "章节课时和学分必须大于 0",
			})
		}
		for _, objectiveID := range chapter.ObjectiveIDs {
			if _, ok := objByID[objectiveID]; !ok {
				report.Issues = append(report.Issues, ValidationIssue{
					Code: "unknown_objective", Severity: "error", ChapterID: chapter.ID,
					Message: "章节引用了不存在的课程目标: " + objectiveID,
				})
				continue
			}
			coveredObjectives[objectiveID] = true
		}
		for _, moduleID := range chapter.ModuleIDs {
			module, ok := modByID[moduleID]
			if !ok {
				report.Issues = append(report.Issues, ValidationIssue{
					Code: "unknown_module", Severity: "error", ChapterID: chapter.ID,
					Message: "章节引用了不存在的必讲模块: " + moduleID,
				})
				continue
			}
			referencedModules[moduleID] = true
			if module.Required {
				totals.RequiredCount++
			}
		}
		for _, prerequisiteID := range chapter.PrerequisiteIDs {
			if prerequisiteID == chapter.ID {
				report.Issues = append(report.Issues, ValidationIssue{
					Code: "self_prerequisite", Severity: "error", ChapterID: chapter.ID,
					Message: "章节不能把自身设为先修",
				})
				continue
			}
			prerequisite, ok := chByID[prerequisiteID]
			if !ok {
				report.Issues = append(report.Issues, ValidationIssue{
					Code: "unknown_prerequisite", Severity: "error", ChapterID: chapter.ID,
					Message: "先修章节不存在: " + prerequisiteID,
				})
				continue
			}
			if prerequisite.Order >= chapter.Order {
				report.Issues = append(report.Issues, ValidationIssue{
					Code: "prerequisite_order", Severity: "error", ChapterID: chapter.ID,
					Message: "先修章节「" + prerequisite.Title + "」的顺序应早于「" + chapter.Title + "」",
				})
			}
		}
	}

	for _, objectiveID := range course.TargetObjectiveIDs {
		if _, ok := objByID[objectiveID]; !ok {
			report.Issues = append(report.Issues, ValidationIssue{
				Code: "unknown_target_objective", Severity: "error",
				Message: "课程目标不存在: " + objectiveID,
			})
			continue
		}
		if !coveredObjectives[objectiveID] {
			report.Issues = append(report.Issues, ValidationIssue{
				Code: "objective_not_covered", Severity: "error",
				Message: "课程目标未被任何章节覆盖: " + objectiveID,
			})
		}
	}
	totals.CoveredGoals = len(coveredObjectives)

	for _, module := range modules {
		if module.Required && !referencedModules[module.ID] {
			report.Issues = append(report.Issues, ValidationIssue{
				Code: "required_module_missing", Severity: "error",
				Message: "必讲模块未安排到章节: " + module.Name,
			})
		}
	}

	if math.Abs(totals.CreditTotal-course.TargetCredits) > 0.01 {
		report.Issues = append(report.Issues, ValidationIssue{
			Code: "credits_mismatch", Severity: "error",
			Message: "学分合计 " + strconv.FormatFloat(totals.CreditTotal, 'f', -1, 64) + " 与目标 " + strconv.FormatFloat(course.TargetCredits, 'f', -1, 64) + " 不一致",
		})
	}
	if totals.HoursTotal != course.TargetHours {
		report.Issues = append(report.Issues, ValidationIssue{
			Code: "hours_mismatch", Severity: "error",
			Message: "课时合计 " + strconv.Itoa(totals.HoursTotal) + " 与目标 " + strconv.Itoa(course.TargetHours) + " 不一致",
		})
	}

	if cycle := DetectCycle(chapters); len(cycle) > 0 {
		report.Cycles = append(report.Cycles, append([]string(nil), cycle...))
		names := make([]string, 0, len(cycle))
		for _, id := range cycle {
			if chapter, ok := chByID[id]; ok {
				names = append(names, chapter.Title)
			} else {
				names = append(names, id)
			}
		}
		report.Issues = append(report.Issues, ValidationIssue{
			Code: "cycle_detected", Severity: "error", Cycle: append([]string(nil), cycle...),
			Message: "先修关系存在循环依赖，发布已阻断: " + joinChinese(names, " → "),
		})
	}

	sort.SliceStable(report.Issues, func(i, j int) bool {
		if report.Issues[i].Code != report.Issues[j].Code {
			return report.Issues[i].Code < report.Issues[j].Code
		}
		return report.Issues[i].Message < report.Issues[j].Message
	})
	report.OK = len(report.Issues) == 0
	report.Totals = totals
	return report
}

func joinChinese(values []string, sep string) string {
	out := ""
	for i, value := range values {
		if i > 0 {
			out += sep
		}
		out += value
	}
	return out
}
