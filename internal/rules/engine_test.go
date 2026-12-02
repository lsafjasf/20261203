package rules

import (
	"strings"
	"testing"
)

func TestPreviewSelectsHigherPriorityCandidate(t *testing.T) {
	candidate := Rule{
		ID: "candidate", Name: "候选规则", Status: StatusStaged, Priority: 95,
		UpdatedAt: "2026-12-03T10:00:00Z",
		Trigger: Trigger{Event: "order.created", Conditions: []Condition{
			{Field: "amount", Label: "订单金额", Operator: "gt", Value: "1000", Unit: "元"},
			{Field: "customer_tier", Label: "客户等级", Operator: "eq", Value: "VIP"},
		}},
		Action: Action{Type: "assign", Target: "金融顾问", Detail: "分配给金融顾问"},
	}
	existing := Rule{
		ID: "existing", Name: "现有规则", Status: StatusEnabled, Priority: 80,
		UpdatedAt: "2026-12-03T09:00:00Z",
		Trigger: Trigger{Event: "order.created", Conditions: []Condition{
			{Field: "amount", Label: "订单金额", Operator: "gt", Value: "1000", Unit: "元"},
		}},
		Action: Action{Type: "notify", Target: "客服主管", Detail: "通知客服主管"},
	}
	response := Preview(candidate, MockEvents()[:2], []Rule{existing})
	if response.Source != "local-mock" {
		t.Fatalf("source = %q, want local-mock", response.Source)
	}
	if response.MatchedCount != 1 {
		t.Fatalf("matched count = %d, want 1", response.MatchedCount)
	}
	first := response.Matches[0]
	if !first.Matched || first.WinningRuleID != "candidate" {
		t.Fatalf("first match = %#v, want candidate to win", first)
	}
	if first.WinningAction == nil || first.WinningAction.Target != "金融顾问" {
		t.Fatalf("winning action = %#v, want 金融顾问", first.WinningAction)
	}
	if !strings.Contains(first.PriorityExplanation, "95") || !strings.Contains(first.PriorityExplanation, "80") {
		t.Fatalf("explanation missing priorities: %q", first.PriorityExplanation)
	}
	if response.Matches[1].Matched {
		t.Fatalf("second event should not match: %#v", response.Matches[1])
	}
}

func TestPreviewTieBreaksByUpdatedAt(t *testing.T) {
	action := Action{Type: "notify", Target: "客服主管"}
	conditions := []Condition{{Field: "amount", Label: "订单金额", Operator: "gt", Value: "1000", Unit: "元"}}
	candidate := Rule{
		ID: "candidate", Name: "候选", Status: StatusStaged, Priority: 80, UpdatedAt: "2026-12-03T10:00:00Z",
		Trigger: Trigger{Event: "order.created", Conditions: conditions}, Action: action,
	}
	existing := Rule{
		ID: "existing", Name: "现有", Status: StatusEnabled, Priority: 80, UpdatedAt: "2026-12-03T11:00:00Z",
		Trigger: Trigger{Event: "order.created", Conditions: conditions}, Action: action,
	}
	response := Preview(candidate, MockEvents()[:1], []Rule{existing})
	if response.Matches[0].WinningRuleID != "existing" {
		t.Fatalf("winner = %q, want more recently updated existing rule", response.Matches[0].WinningRuleID)
	}
}

func TestEvaluateConditionMissingField(t *testing.T) {
	ok, reason := evaluateCondition(
		Condition{Field: "stock", Label: "库存", Operator: "lt", Value: "10"},
		map[string]any{"amount": 20},
	)
	if ok || !strings.Contains(reason, "缺少字段") {
		t.Fatalf("result = %t, %q, want missing field", ok, reason)
	}
}

func TestPreviewIncludesNoHitExplanation(t *testing.T) {
	candidate := Rule{
		ID: "candidate", Name: "候选", Status: StatusStaged, Priority: 50,
		Trigger: Trigger{Event: "inventory.low", Conditions: []Condition{
			{Field: "stock", Label: "库存", Operator: "lt", Value: "1"},
		}},
		Action: Action{Type: "notify", Target: "采购组"},
	}
	event := MockEvents()[6]
	response := Preview(candidate, []Event{event}, nil)
	if response.Matches[0].Matched || !strings.Contains(response.Matches[0].PriorityExplanation, "未找到命中规则") {
		t.Fatalf("match = %#v, want no hit explanation", response.Matches[0])
	}
}
