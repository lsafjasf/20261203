package rules

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func Analyze(candidate Rule, existing []Rule) Analysis {
	analysis := Analysis{
		CanEnable:   true,
		Conflicts:   []Conflict{},
		Ambiguities: []Issue{},
	}
	analysis.Ambiguities = collectParseAmbiguities(candidate.Description, candidate)
	for _, other := range existing {
		if other.ID == candidate.ID || other.Status != StatusEnabled {
			continue
		}
		if !eventsOverlap(candidate.Trigger.Event, other.Trigger.Event) {
			continue
		}
		if !conditionsOverlap(candidate.Trigger.Conditions, other.Trigger.Conditions) {
			continue
		}
		analysis.Conflicts = append(analysis.Conflicts, classifyOverlap(candidate, other)...)
	}

	errorCount := 0
	warningCount := 0
	for _, issue := range analysis.Ambiguities {
		if issue.Severity == "error" {
			errorCount++
		} else {
			warningCount++
		}
	}
	for _, conflict := range analysis.Conflicts {
		if conflict.Severity == "error" {
			errorCount++
		} else {
			warningCount++
		}
	}
	analysis.CanEnable = errorCount == 0
	switch {
	case errorCount > 0:
		analysis.Summary = fmt.Sprintf("发现 %d 个阻断项和 %d 个提示，修正后才能启用。", errorCount, warningCount)
	case warningCount > 0:
		analysis.Summary = fmt.Sprintf("可启用，但有 %d 个范围或优先级提示需要确认。", warningCount)
	default:
		analysis.Summary = "未发现冲突，规则范围与优先级清晰。"
	}
	return analysis
}

func eventsOverlap(left, right string) bool {
	if left == "" || right == "" || left == "any" || right == "any" {
		return true
	}
	return left == right
}

func conditionsOverlap(left, right []Condition) bool {
	for _, leftCondition := range left {
		for _, rightCondition := range right {
			if leftCondition.Field != rightCondition.Field {
				continue
			}
			if !conditionPairOverlaps(leftCondition, rightCondition) {
				return false
			}
		}
	}
	return true
}

func conditionPairOverlaps(left, right Condition) bool {
	if left.Operator == "neq" || right.Operator == "neq" {
		return true
	}
	leftLow, leftHigh, leftNumeric := numericRange(left)
	rightLow, rightHigh, rightNumeric := numericRange(right)
	if leftNumeric && rightNumeric {
		return math.Max(leftLow, rightLow) <= math.Min(leftHigh, rightHigh)
	}
	switch {
	case left.Operator == "eq" && right.Operator == "eq":
		return strings.EqualFold(left.Value, right.Value)
	case left.Operator == "eq" && right.Operator == "contains":
		return strings.Contains(strings.ToLower(right.Value), strings.ToLower(left.Value))
	case left.Operator == "contains" && right.Operator == "eq":
		return strings.Contains(strings.ToLower(left.Value), strings.ToLower(right.Value))
	case left.Operator == "contains" && right.Operator == "contains":
		return true
	default:
		return true
	}
}

func numericRange(condition Condition) (float64, float64, bool) {
	value, err := strconv.ParseFloat(condition.Value, 64)
	if err != nil {
		return 0, 0, false
	}
	switch condition.Operator {
	case "gt":
		return value + 0.000001, math.Inf(1), true
	case "gte":
		return value, math.Inf(1), true
	case "lt":
		return math.Inf(-1), value - 0.000001, true
	case "lte":
		return math.Inf(-1), value, true
	case "eq":
		return value, value, true
	default:
		return math.Inf(-1), math.Inf(1), true
	}
}

func classifyOverlap(candidate, other Rule) []Conflict {
	conflicts := make([]Conflict, 0, 2)
	sameAction := candidate.Action.Type == other.Action.Type
	sameTarget := strings.EqualFold(strings.TrimSpace(candidate.Action.Target), strings.TrimSpace(other.Action.Target))
	scopeText := overlapDescription(candidate, other)

	if sameAction && sameTarget {
		conflicts = append(conflicts, Conflict{
			Severity:       "warning",
			Code:           "rule.duplicate",
			ExistingRuleID: other.ID,
			ExistingName:   other.Name,
			Message:        "与现有规则「" + other.Name + "」在同一范围执行完全相同的动作，可能重复通知或重复建单。",
			Suggestion:     "合并为一条规则，或补充更细的条件以区分两者。",
		})
	} else {
		conflicts = append(conflicts, Conflict{
			Severity:       "error",
			Code:           "action.conflict",
			ExistingRuleID: other.ID,
			ExistingName:   other.Name,
			Message:        "与现有规则「" + other.Name + "」在" + scopeText + "重叠，但动作不同：" + actionSummary(candidate.Action) + " vs " + actionSummary(other.Action) + "。",
			Suggestion:     "调整条件使范围互斥，或统一两条规则的动作。",
		})
	}

	if candidate.Priority == other.Priority && !(sameAction && sameTarget) {
		conflicts = append(conflicts, Conflict{
			Severity:       "warning",
			Code:           "priority.tie",
			ExistingRuleID: other.ID,
			ExistingName:   other.Name,
			Message:        fmt.Sprintf("重叠范围内的优先级同为 %d，命中顺序将依赖最近更新时间，结果不够确定。", candidate.Priority),
			Suggestion:     "为规则设置不同优先级，或在条件中明确互斥范围。",
		})
	}
	if candidate.Priority < other.Priority && !(sameAction && sameTarget) {
		conflicts = append(conflicts, Conflict{
			Severity:       "warning",
			Code:           "rule.shadowed",
			ExistingRuleID: other.ID,
			ExistingName:   other.Name,
			Message:        fmt.Sprintf("现有规则优先级 %d 高于本规则 %d，重叠事件会先命中现有规则。", other.Priority, candidate.Priority),
			Suggestion:     "若本规则应胜出，提高优先级；否则收窄条件。",
		})
	}
	if candidate.Priority > other.Priority && !(sameAction && sameTarget) {
		conflicts = append(conflicts, Conflict{
			Severity:       "warning",
			Code:           "rule.shadows_existing",
			ExistingRuleID: other.ID,
			ExistingName:   other.Name,
			Message:        fmt.Sprintf("本规则优先级 %d 高于「%s」的 %d，启用后可能覆盖现有行为。", candidate.Priority, other.Name, other.Priority),
			Suggestion:     "在预览中确认重叠事件的最终动作符合预期。",
		})
	}
	return conflicts
}

func overlapDescription(candidate, other Rule) string {
	event := EventLabel(candidate.Trigger.Event)
	if candidate.Trigger.Event == other.Trigger.Event {
		event = "「" + event + "」场景"
	}
	fields := make([]string, 0, 3)
	for _, condition := range candidate.Trigger.Conditions {
		for _, otherCondition := range other.Trigger.Conditions {
			if condition.Field == otherCondition.Field {
				fields = append(fields, condition.Label)
				break
			}
		}
	}
	if len(fields) == 0 {
		return event
	}
	return event + "的「" + strings.Join(fields, "、") + "」条件"
}

func actionSummary(action Action) string {
	label := actionLabel(action)
	if action.Target != "" {
		return label + "「" + action.Target + "」"
	}
	return label
}

func DescribeCondition(condition Condition) string {
	return condition.Label + " " + operatorLabel(condition.Operator) + " " + condition.Value + condition.Unit
}
