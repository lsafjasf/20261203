package rules

import "testing"

func testRule(id, event string, conditions []Condition, action Action, priority int) Rule {
	return Rule{
		ID: id, Name: id, Description: "测试规则", Status: StatusEnabled, Priority: priority,
		Trigger: Trigger{Event: event, Conditions: conditions},
		Action:  action,
	}
}

func TestAnalyzeBlocksDifferentActionOverlap(t *testing.T) {
	existing := testRule("existing", "order.created", []Condition{
		{Field: "amount", Label: "订单金额", Operator: "gt", Value: "1000", Unit: "元"},
		{Field: "customer_tier", Label: "客户等级", Operator: "eq", Value: "VIP"},
	}, Action{Type: "notify", Target: "客服主管"}, 80)
	candidate := testRule("candidate", "order.created", []Condition{
		{Field: "amount", Label: "订单金额", Operator: "gt", Value: "1200", Unit: "元"},
		{Field: "customer_tier", Label: "客户等级", Operator: "eq", Value: "VIP"},
	}, Action{Type: "assign", Target: "财务组"}, 80)
	analysis := Analyze(candidate, []Rule{existing})
	if analysis.CanEnable {
		t.Fatal("candidate with overlapping conflicting action should be blocked")
	}
	if len(analysis.Conflicts) < 2 {
		t.Fatalf("conflicts = %#v, want action conflict and priority tie", analysis.Conflicts)
	}
	if analysis.Conflicts[0].Code != "action.conflict" {
		t.Fatalf("first conflict = %q, want action.conflict", analysis.Conflicts[0].Code)
	}
}

func TestAnalyzeAllowsDisjointRanges(t *testing.T) {
	existing := testRule("existing", "order.created", []Condition{
		{Field: "amount", Label: "订单金额", Operator: "gt", Value: "1000", Unit: "元"},
	}, Action{Type: "notify", Target: "客服主管"}, 80)
	candidate := testRule("candidate", "order.created", []Condition{
		{Field: "amount", Label: "订单金额", Operator: "lt", Value: "500", Unit: "元"},
	}, Action{Type: "assign", Target: "财务组"}, 60)
	analysis := Analyze(candidate, []Rule{existing})
	if !analysis.CanEnable || len(analysis.Conflicts) != 0 {
		t.Fatalf("analysis = %#v, want clean", analysis)
	}
}

func TestAnalyzeDetectsDuplicateButAllowsEnable(t *testing.T) {
	existing := testRule("existing", "order.created", []Condition{
		{Field: "customer_tier", Label: "客户等级", Operator: "eq", Value: "VIP"},
	}, Action{Type: "notify", Target: "客服主管"}, 80)
	candidate := testRule("candidate", "order.created", []Condition{
		{Field: "customer_tier", Label: "客户等级", Operator: "eq", Value: "VIP"},
	}, Action{Type: "notify", Target: "客服主管"}, 80)
	analysis := Analyze(candidate, []Rule{existing})
	if !analysis.CanEnable {
		t.Fatal("duplicate warning should not block")
	}
	if len(analysis.Conflicts) != 1 || analysis.Conflicts[0].Code != "rule.duplicate" {
		t.Fatalf("conflicts = %#v, want one duplicate", analysis.Conflicts)
	}
}

func TestAnalyzeDifferentEventDoesNotConflict(t *testing.T) {
	existing := testRule("existing", "payment.failed", nil, Action{Type: "notify", Target: "客服主管"}, 80)
	candidate := testRule("candidate", "order.created", nil, Action{Type: "notify", Target: "客服主管"}, 80)
	analysis := Analyze(candidate, []Rule{existing})
	if len(analysis.Conflicts) != 0 {
		t.Fatalf("conflicts = %#v, want none", analysis.Conflicts)
	}
}

func TestAnalyzeIgnoresNonEnabledRules(t *testing.T) {
	existing := testRule("existing", "order.created", nil, Action{Type: "assign", Target: "财务组"}, 80)
	existing.Status = StatusStaged
	candidate := testRule("candidate", "order.created", nil, Action{Type: "notify", Target: "客服主管"}, 80)
	analysis := Analyze(candidate, []Rule{existing})
	if len(analysis.Conflicts) != 0 {
		t.Fatalf("conflicts = %#v, want none for staged rule", analysis.Conflicts)
	}
}

func TestConditionPairOverlaps(t *testing.T) {
	cases := []struct {
		left, right Condition
		want        bool
	}{
		{Condition{Field: "amount", Operator: "gt", Value: "100"}, Condition{Field: "amount", Operator: "gte", Value: "100"}, true},
		{Condition{Field: "amount", Operator: "lt", Value: "100"}, Condition{Field: "amount", Operator: "gte", Value: "100"}, false},
		{Condition{Field: "tier", Operator: "eq", Value: "VIP"}, Condition{Field: "tier", Operator: "eq", Value: "普通"}, false},
		{Condition{Field: "tier", Operator: "eq", Value: "VIP"}, Condition{Field: "tier", Operator: "neq", Value: "VIP"}, true},
	}
	for _, test := range cases {
		if got := conditionPairOverlaps(test.left, test.right); got != test.want {
			t.Fatalf("overlap(%#v, %#v) = %t, want %t", test.left, test.right, got, test.want)
		}
	}
}
