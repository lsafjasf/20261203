package rules

import (
	"strings"
	"testing"
)

func TestParseOrderRule(t *testing.T) {
	result := Parse("当订单金额超过 1000 元且客户等级为 VIP 时，通知客服主管优先跟进")
	if result.Rule.Trigger.Event != "order.created" {
		t.Fatalf("event = %q, want order.created", result.Rule.Trigger.Event)
	}
	if got := findValue(result.Rule.Trigger.Conditions, "amount"); got != "1000" {
		t.Fatalf("amount = %q, want 1000", got)
	}
	if got := findValue(result.Rule.Trigger.Conditions, "customer_tier"); got != "VIP" {
		t.Fatalf("customer tier = %q, want VIP", got)
	}
	if result.Rule.Action.Type != "notify" || result.Rule.Action.Target != "客服主管" {
		t.Fatalf("action = %#v, want notify 客服主管", result.Rule.Action)
	}
	if result.Confidence < 0.8 {
		t.Fatalf("confidence = %v, want >= 0.8", result.Confidence)
	}
	if len(result.Ambiguities) != 0 {
		t.Fatalf("ambiguities = %#v, want none", result.Ambiguities)
	}
}

func TestParsePaymentFailureRule(t *testing.T) {
	result := Parse("当支付连续 3 次失败时，升级为 P1 高优先级工单")
	if result.Rule.Trigger.Event != "payment.failed" {
		t.Fatalf("event = %q, want payment.failed", result.Rule.Trigger.Event)
	}
	if got := findValue(result.Rule.Trigger.Conditions, "failure_count"); got != "3" {
		t.Fatalf("failure count = %q, want 3", got)
	}
	if result.Rule.Action.Type != "escalate" {
		t.Fatalf("action type = %q, want escalate", result.Rule.Action.Type)
	}
	if result.Rule.Priority != 80 {
		t.Fatalf("priority = %d, want 80", result.Rule.Priority)
	}
	count := 0
	for _, step := range result.Steps {
		if strings.Contains(step, "连续失败次数") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("duplicate condition steps = %d, want 1: %#v", count, result.Steps)
	}
}

func TestParseTicketTimeoutRule(t *testing.T) {
	result := Parse("当工单超过 24 小时未响应时，分配给售后组")
	if result.Rule.Trigger.Event != "ticket.no_response" {
		t.Fatalf("event = %q, want ticket.no_response", result.Rule.Trigger.Event)
	}
	if got := findValue(result.Rule.Trigger.Conditions, "waiting_hours"); got != "24" {
		t.Fatalf("waiting hours = %q, want 24", got)
	}
	if result.Rule.Action.Type != "assign" || result.Rule.Action.Target != "售后组" {
		t.Fatalf("action = %#v, want assign 售后组", result.Rule.Action)
	}
}

func TestParseAmountWan(t *testing.T) {
	result := Parse("当订单金额超过 1 万元时，通知大客户经理")
	if got := findValue(result.Rule.Trigger.Conditions, "amount"); got != "10000" {
		t.Fatalf("amount = %q, want 10000", got)
	}
	if result.Rule.Trigger.Conditions[0].Unit != "元" {
		t.Fatalf("unit = %q, want 元", result.Rule.Trigger.Conditions[0].Unit)
	}
}

func TestParseAmbiguousRule(t *testing.T) {
	result := Parse("当高额订单的客户为部分会员时，尽快通知客服处理")
	if result.Rule.Trigger.Event != "order.created" {
		t.Fatalf("event = %q, want order.created", result.Rule.Trigger.Event)
	}
	if len(result.Rule.Trigger.Conditions) != 0 {
		t.Fatalf("conditions = %#v, want empty", result.Rule.Trigger.Conditions)
	}
	codes := map[string]bool{}
	for _, issue := range result.Ambiguities {
		codes[issue.Code] = true
	}
	for _, code := range []string{"scope.broad", "threshold.vague", "scope.vague", "action.vague"} {
		if !codes[code] {
			t.Fatalf("missing ambiguity %q in %#v", code, result.Ambiguities)
		}
	}
}

func TestParseUnknownEventIsBlocking(t *testing.T) {
	result := Parse("当每月 15 号时，通知财务部")
	if result.Rule.Trigger.Event != "" {
		t.Fatalf("event = %q, want empty", result.Rule.Trigger.Event)
	}
	found := false
	for _, issue := range result.Ambiguities {
		if issue.Code == "scope.event_missing" && issue.Severity == "error" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing scope.event_missing error: %#v", result.Ambiguities)
	}
}

func findValue(conditions []Condition, field string) string {
	for _, condition := range conditions {
		if condition.Field == field {
			return condition.Value
		}
	}
	return ""
}
