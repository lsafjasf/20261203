package rules

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

func Preview(candidate Rule, examples []Event, existing []Rule) PreviewResponse {
	response := PreviewResponse{
		Source:  "local-mock",
		Matches: make([]PreviewResult, 0, len(examples)),
	}
	for _, event := range examples {
		result := PreviewResult{
			EventID:   event.ID,
			EventName: event.Name,
			EventType: event.Type,
			Hits:      []CandidateHit{},
		}
		candidateHit := evaluateRule(candidate, event, true)
		result.Hits = append(result.Hits, candidateHit)
		for _, rule := range existing {
			if rule.Status != StatusEnabled || rule.ID == candidate.ID {
				continue
			}
			hit := evaluateRule(rule, event, false)
			if hit.Matched {
				result.Hits = append(result.Hits, hit)
			}
		}
		sort.SliceStable(result.Hits, func(i, j int) bool {
			if result.Hits[i].Matched != result.Hits[j].Matched {
				return result.Hits[i].Matched
			}
			if result.Hits[i].Priority != result.Hits[j].Priority {
				return result.Hits[i].Priority > result.Hits[j].Priority
			}
			if result.Hits[i].UpdatedAt != result.Hits[j].UpdatedAt {
				return result.Hits[i].UpdatedAt > result.Hits[j].UpdatedAt
			}
			return result.Hits[i].RuleID < result.Hits[j].RuleID
		})
		matchedHits := make([]CandidateHit, 0, len(result.Hits))
		for index := range result.Hits {
			if result.Hits[index].Matched {
				matchedHits = append(matchedHits, result.Hits[index])
			}
		}
		if len(matchedHits) > 0 {
			result.Matched = true
			result.Hits[0].Selected = true
			result.WinningRuleID = result.Hits[0].RuleID
			action := result.Hits[0].Action
			result.WinningAction = &action
			response.MatchedCount++
		}
		result.PriorityExplanation = explainPriority(event, matchedHits)
		response.Matches = append(response.Matches, result)
	}
	response.Summary = fmt.Sprintf("共 %d 个示例事件，%d 个至少命中一条规则；来源为本地 mock。", len(examples), response.MatchedCount)
	return response
}

func evaluateRule(rule Rule, event Event, isCandidate bool) CandidateHit {
	hit := CandidateHit{
		RuleID: rule.ID, Name: rule.Name, Status: rule.Status, UpdatedAt: rule.UpdatedAt,
		Priority: rule.Priority, Action: rule.Action, IsCandidate: isCandidate,
	}
	if rule.Trigger.Event == "" || event.Type != rule.Trigger.Event {
		hit.Reason = "事件类型不匹配（" + event.Type + "）"
		return hit
	}
	if len(rule.Trigger.Conditions) == 0 {
		hit.Matched = true
		hit.Reason = "场景命中，规则无条件限制"
		return hit
	}
	reasons := make([]string, 0, len(rule.Trigger.Conditions))
	for _, condition := range rule.Trigger.Conditions {
		ok, reason := evaluateCondition(condition, event.Fields)
		if !ok {
			hit.Reason = reason
			return hit
		}
		reasons = append(reasons, reason)
	}
	hit.Matched = true
	hit.Reason = strings.Join(reasons, "；")
	return hit
}

func evaluateCondition(condition Condition, fields map[string]any) (bool, string) {
	actual, exists := fields[condition.Field]
	if !exists {
		return false, fmt.Sprintf("缺少字段 %s", condition.Label)
	}
	if condition.Operator == "contains" {
		ok := strings.Contains(strings.ToLower(fmt.Sprint(actual)), strings.ToLower(condition.Value))
		return ok, fmt.Sprintf("%s 包含「%s」=%t", condition.Label, condition.Value, ok)
	}
	expectedNumber, expectedIsNumber := parseNumber(condition.Value)
	actualNumber, actualIsNumber := parseNumber(actual)
	if expectedIsNumber && actualIsNumber {
		ok := compareNumbers(condition.Operator, actualNumber, expectedNumber)
		return ok, fmt.Sprintf("%s %.0f %s %.0f%s=%t", condition.Label, actualNumber, operatorSymbol(condition.Operator), expectedNumber, condition.Unit, ok)
	}
	actualText := strings.TrimSpace(fmt.Sprint(actual))
	ok := false
	switch condition.Operator {
	case "eq":
		ok = strings.EqualFold(actualText, strings.TrimSpace(condition.Value))
	case "neq":
		ok = !strings.EqualFold(actualText, strings.TrimSpace(condition.Value))
	default:
		return false, "字段「" + condition.Label + "」不是可比较的数值"
	}
	return ok, fmt.Sprintf("%s「%s」%s「%s」=%t", condition.Label, actualText, operatorSymbol(condition.Operator), condition.Value, ok)
}

func parseNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case json.Number:
		number, err := typed.Float64()
		return number, err == nil
	case string:
		number, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return number, err == nil
	default:
		return 0, false
	}
}

func compareNumbers(operator string, actual, expected float64) bool {
	switch operator {
	case "gt":
		return actual > expected
	case "gte":
		return actual >= expected
	case "lt":
		return actual < expected
	case "lte":
		return actual <= expected
	case "neq":
		return actual != expected
	default:
		return actual == expected
	}
}

func operatorSymbol(operator string) string {
	switch operator {
	case "gt":
		return ">"
	case "gte":
		return "≥"
	case "lt":
		return "<"
	case "lte":
		return "≤"
	case "neq":
		return "≠"
	default:
		return "="
	}
}

func explainPriority(event Event, hits []CandidateHit) string {
	if len(hits) == 0 {
		return "本地 mock 未找到命中规则；该事件不会触发任何动作。"
	}
	if len(hits) == 1 {
		return fmt.Sprintf("仅规则「%s」命中，优先级 %d，直接执行%s。", hits[0].Name, hits[0].Priority, actionSummary(hits[0].Action))
	}
	names := make([]string, 0, len(hits))
	for _, hit := range hits {
		names = append(names, fmt.Sprintf("「%s」(%d)", hit.Name, hit.Priority))
	}
	explanation := fmt.Sprintf("「%s」同时命中 %d 条规则：%s。按优先级降序，%s 胜出；同优先级再按最近更新时间排序。",
		event.Name, len(hits), strings.Join(names, "、"), hits[0].Name)
	return explanation
}
