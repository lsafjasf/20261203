package mocknote

import (
	"strings"
	"testing"

	"errortexts/internal/domain"
)

func TestGenerateIsDeterministicAndLocalized(t *testing.T) {
	entry := &domain.TextEntry{
		ErrorCode: "E1001", ProcessID: "refund", ProcessVersion: 2,
		Locale: "zh-CN", SupportTicket: "SUP-42",
		Recovery: []domain.RecoveryAction{{ID: "r1", Label: "重新发起退款"}},
	}
	first := Generate(entry, "退款流程")
	second := Generate(entry, "退款流程")
	if len(first) != 3 {
		t.Fatalf("candidate count = %d, want 3", len(first))
	}
	for i := range first {
		if first[i].Content != second[i].Content {
			t.Fatalf("candidates are not deterministic: %q vs %q", first[i].Content, second[i].Content)
		}
		if !strings.Contains(first[i].Content, "E1001") {
			t.Fatalf("candidate missing error code: %q", first[i].Content)
		}
	}

	enEntry := *entry
	enEntry.Locale = "en-US"
	en := Generate(&enEntry, "Refund")
	if !strings.Contains(en[2].Content, "SUP-42") {
		t.Fatalf("english ticket candidate missing support number: %q", en[2].Content)
	}
}
