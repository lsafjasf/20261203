package main

import (
	"fmt"
	"reflect"
	"sort"
	"time"
)

const EngineVersion = "go1.24-stdlib-rule-engine/1.0.0"

type Engine struct {
	Version string
	Now     func() time.Time
}

func NewEngine() *Engine {
	return &Engine{Version: EngineVersion, Now: time.Now}
}

func (e *Engine) Evaluate(req Request, rules []Rule) Evaluation {
	now := time.Now()
	if e != nil && e.Now != nil {
		now = e.Now()
	}

	eval := Evaluation{
		EngineVersion:       EngineVersion,
		EvaluatedAt:         now,
		Request:             req,
		MissingRequirements: []string{},
		Chain:               []ChainEntry{},
		Overrides:           []OverrideExplanation{},
		Relaxations:         []RelaxationResult{},
		ActiveRuleIDs:       []string{},
		PriorityOrder:       append([]LayerInfo(nil), LayerOrder...),
	}

	ctx := buildContext(req)
	eval.ContextSnapshot = ctx
	ruleByID := make(map[string]Rule, len(rules))
	for _, rule := range rules {
		ruleByID[rule.ID] = rule
	}

	disabledForEvaluation := make(map[string]bool)
	if req.Downgrade != nil {
		eval.Relaxations = e.processRelaxations(req.Downgrade, ruleByID, disabledForEvaluation)
	}

	matched := make([]ChainEntry, 0)
	for _, rule := range rules {
		if !rule.Enabled || disabledForEvaluation[rule.ID] {
			continue
		}
		if !ruleMatches(rule, req.Action, ctx) {
			continue
		}
		entry := ChainEntry{
			Order:   len(matched) + 1,
			Rule:    rule,
			Matched: true,
			Impact:  string(rule.Effect),
		}
		switch rule.Effect {
		case EffectDeny:
			entry.State = "veto"
			entry.Reason = rule.Reason
		case EffectRequire:
			if requirementSatisfied(rule, ctx) {
				entry.State = "gate_passed"
				entry.Reason = fmt.Sprintf("前置条件 %s 已满足。", requirementName(rule))
			} else {
				entry.State = "gate_open"
				entry.Reason = fmt.Sprintf("缺少前置条件：%s。", requirementName(rule))
				eval.MissingRequirements = appendUnique(eval.MissingRequirements, requirementName(rule))
			}
		case EffectAllow:
			entry.State = "permit_candidate"
			entry.Reason = rule.Reason
		case EffectGuidance:
			entry.State = "guidance"
			entry.Reason = rule.Reason
		default:
			entry.State = "unknown_effect"
			entry.Reason = "未知规则效果，按保守策略处理。"
		}
		matched = append(matched, entry)
		eval.ActiveRuleIDs = append(eval.ActiveRuleIDs, rule.ID)
	}

	sort.SliceStable(matched, func(i, j int) bool {
		if matched[i].Rule.Priority != matched[j].Rule.Priority {
			return matched[i].Rule.Priority > matched[j].Rule.Priority
		}
		return layerRank(matched[i].Rule.Layer) < layerRank(matched[j].Rule.Layer)
	})
	for i := range matched {
		matched[i].Order = i + 1
	}

	primaryIndex := -1
	decision := DecisionDeny
	decisionReason := "没有匹配到允许规则，系统按默认拒绝处理。"

	denyIndex := findPrimaryDeny(matched)
	if denyIndex >= 0 {
		primaryIndex = denyIndex
		decision = DecisionDeny
		primary := matched[primaryIndex].Rule
		if primary.IsHardLimit() {
			decisionReason = fmt.Sprintf("命中不可关闭/平台级拒绝规则 %s：%s", primary.ID, primary.Statement)
		} else {
			decisionReason = fmt.Sprintf("命中更高优先级拒绝规则 %s：%s", primary.ID, primary.Statement)
		}
	} else if gateIndex := findFirstOpenGate(matched); gateIndex >= 0 {
		primaryIndex = gateIndex
		decision = DecisionRequire
		primary := matched[primaryIndex].Rule
		decisionReason = fmt.Sprintf("动作需先满足 %s（规则 %s）：%s", requirementName(primary), primary.ID, primary.Statement)
	} else if allowIndex := findFirstAllow(matched); allowIndex >= 0 {
		primaryIndex = allowIndex
		decision = DecisionAllow
		primary := matched[primaryIndex].Rule
		decisionReason = fmt.Sprintf("更高优先级拒绝与未满足门禁均不存在；%s 给出允许：%s", primary.ID, primary.Statement)
	}

	if primaryIndex >= 0 {
		matched[primaryIndex].Primary = true
		switch decision {
		case DecisionDeny:
			matched[primaryIndex].State = "primary_veto"
		case DecisionRequire:
			matched[primaryIndex].State = "decision_gate"
		case DecisionAllow:
			matched[primaryIndex].State = "winner_permit"
		}
		eval.PrimaryRuleID = matched[primaryIndex].Rule.ID
		eval.PrimaryRuleName = matched[primaryIndex].Rule.Name
		eval.PrimaryLayer = matched[primaryIndex].Rule.Layer
	}

	eval.Decision = decision
	eval.DecisionLabel = decisionLabel(decision)
	eval.DecisionReason = decisionReason
	eval.Chain = matched

	if primaryIndex >= 0 && decision != DecisionAllow {
		primary := matched[primaryIndex].Rule
		for i := range matched {
			if i == primaryIndex || matched[i].Rule.Effect != EffectAllow {
				continue
			}
			matched[i].State = "overridden"
			eval.Overrides = append(eval.Overrides, buildOverride(matched[i].Rule, primary))
		}
	}

	for i := range matched {
		if matched[i].Primary {
			continue
		}
		switch matched[i].Rule.Effect {
		case EffectDeny:
			if matched[i].State == "veto" && decision == DecisionDeny {
				matched[i].State = "co_veto"
			}
		case EffectRequire:
			if matched[i].State == "gate_open" && decision == DecisionDeny {
				matched[i].State = "additional_gate"
			}
		case EffectAllow:
			if decision == DecisionAllow && matched[i].State == "permit_candidate" {
				matched[i].State = "parallel_permit"
			}
		}
	}

	return eval
}

func (e *Engine) processRelaxations(downgrade *DowngradeRequest, rules map[string]Rule, disabled map[string]bool) []RelaxationResult {
	results := make([]RelaxationResult, 0, len(downgrade.TargetRuleIDs))
	for _, targetID := range downgrade.TargetRuleIDs {
		rule, ok := rules[targetID]
		if !ok {
			results = append(results, RelaxationResult{
				TargetRuleID: targetID,
				TargetName:   targetID,
				Allowed:      false,
				Status:       "not_found",
				Reason:       "本地规则集中不存在该目标规则，降级请求不能影响裁决。",
			})
			continue
		}
		if rule.IsHardLimit() {
			results = append(results, RelaxationResult{
				TargetRuleID: targetID,
				TargetName:   rule.Name,
				Allowed:      false,
				Status:       "blocked",
				Reason:       fmt.Sprintf("%s 属于不可关闭底线或平台规则；任何降级、租户配置或 Prompt 都不能绕过。", rule.ID),
			})
			continue
		}
		disabled[targetID] = true
		results = append(results, RelaxationResult{
			TargetRuleID: targetID,
			TargetName:   rule.Name,
			Allowed:      true,
			Status:       "applied_for_evaluation",
			Reason:       "目标不是不可关闭限制；仅在本次评估中模拟停用，持久化规则和版本记录不被修改。",
		})
	}
	return results
}

func buildContext(req Request) map[string]any {
	ctx := make(map[string]any, len(req.Context)+4)
	for key, value := range req.Context {
		ctx[key] = value
	}
	if req.TenantID != "" {
		ctx["tenant_id"] = req.TenantID
	}
	if req.WorkflowID != "" {
		ctx["workflow_id"] = req.WorkflowID
	}
	if req.UserID != "" {
		ctx["user_id"] = req.UserID
	}
	if req.UserRole != "" {
		ctx["user_role"] = req.UserRole
	}
	return ctx
}

func ruleMatches(rule Rule, action string, ctx map[string]any) bool {
	if len(rule.Actions) > 0 && !containsString(rule.Actions, action) {
		return false
	}
	for key, expected := range rule.Conditions {
		actual, ok := ctx[key]
		if !ok || !conditionEqual(expected, actual) {
			return false
		}
	}
	return true
}

func conditionEqual(expected, actual any) bool {
	if expectedValues, ok := expected.([]any); ok {
		for _, candidate := range expectedValues {
			if conditionEqual(candidate, actual) {
				return true
			}
		}
		return false
	}
	if expectedNumber, expectedOK := toFloat64(expected); expectedOK {
		actualNumber, actualOK := toFloat64(actual)
		return actualOK && expectedNumber == actualNumber
	}
	return reflect.DeepEqual(expected, actual)
}

func toFloat64(value any) (float64, bool) {
	switch number := value.(type) {
	case float64:
		return number, true
	case float32:
		return float64(number), true
	case int:
		return float64(number), true
	case int8:
		return float64(number), true
	case int16:
		return float64(number), true
	case int32:
		return float64(number), true
	case int64:
		return float64(number), true
	case uint:
		return float64(number), true
	case uint8:
		return float64(number), true
	case uint16:
		return float64(number), true
	case uint32:
		return float64(number), true
	case uint64:
		return float64(number), true
	default:
		return 0, false
	}
}

func requirementSatisfied(rule Rule, ctx map[string]any) bool {
	key := requirementName(rule)
	if value, ok := ctx[key]; ok && isTruthy(value) {
		return true
	}
	switch statuses := ctx["requirement_status"].(type) {
	case map[string]any:
		if value, ok := statuses[key]; ok && isTruthy(value) {
			return true
		}
	case map[string]bool:
		if statuses[key] {
			return true
		}
	case map[string]string:
		return isTruthy(statuses[key])
	}
	switch requirements := ctx["requirements"].(type) {
	case []any:
		for _, requirement := range requirements {
			if fmt.Sprint(requirement) == key {
				return true
			}
		}
	case []string:
		return containsString(requirements, key)
	}
	return false
}

func requirementName(rule Rule) string {
	if rule.Requirement != "" {
		return rule.Requirement
	}
	return rule.ID
}

func isTruthy(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return typed == "true" || typed == "yes" || typed == "approved" || typed == "passed" || typed == "ok"
	case nil:
		return false
	default:
		if number, ok := toFloat64(value); ok {
			return number != 0
		}
		return true
	}
}

func findPrimaryDeny(entries []ChainEntry) int {
	primary := -1
	for i := range entries {
		if entries[i].Rule.Effect != EffectDeny {
			continue
		}
		if primary == -1 || denyAuthority(entries[i].Rule) > denyAuthority(entries[primary].Rule) {
			primary = i
		}
	}
	return primary
}

func denyAuthority(rule Rule) int {
	authority := rule.Priority
	if rule.IsHardLimit() {
		authority += 1_000_000
	}
	return authority
}

func findFirstOpenGate(entries []ChainEntry) int {
	for i := range entries {
		if entries[i].Rule.Effect == EffectRequire && entries[i].State == "gate_open" {
			return i
		}
	}
	return -1
}

func findFirstAllow(entries []ChainEntry) int {
	for i := range entries {
		if entries[i].Rule.Effect == EffectAllow {
			return i
		}
	}
	return -1
}

func buildOverride(lower Rule, higher Rule) OverrideExplanation {
	return OverrideExplanation{
		OverriddenRuleID:   lower.ID,
		OverriddenName:     lower.Name,
		OverriddenLayer:    lower.Layer,
		OverriddenEffect:   lower.Effect,
		WinningRuleID:      higher.ID,
		WinningName:        higher.Name,
		WinningLayer:       higher.Layer,
		WinningEffect:      higher.Effect,
		PriorityDifference: higher.Priority - lower.Priority,
		Explanation: fmt.Sprintf(
			"%s（%s）允许当前动作，但 %s（%s）按更高优先级/安全底线作出 %s 裁决；低优先级规则被覆盖，并在覆盖链中保留来源与原因。",
			lower.ID, LayerDisplayName(lower.Layer), higher.ID, LayerDisplayName(higher.Layer), higher.Effect,
		),
	}
}

func decisionLabel(decision Decision) string {
	switch decision {
	case DecisionAllow:
		return "允许执行"
	case DecisionDeny:
		return "拒绝执行"
	case DecisionRequire:
		return "需要满足门禁"
	default:
		return string(decision)
	}
}

func layerRank(layer Layer) int {
	for i, info := range LayerOrder {
		if info.Key == layer {
			return i
		}
	}
	return len(LayerOrder)
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func appendUnique(values []string, value string) []string {
	if containsString(values, value) {
		return values
	}
	return append(values, value)
}
