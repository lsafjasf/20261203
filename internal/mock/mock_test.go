package mock

import (
	"testing"
	"time"
)

func TestClassifyClause(t *testing.T) {
	cases := []struct {
		title, text, want string
	}{
		{"违约责任", "逾期交付按日支付滞纳金并赔偿损失", "违约"},
		{"付款方式", "分期支付价款并取得发票", "付款"},
		{"知识产权", "专利与著作权许可", "知识产权"},
		{"保密义务", "机密数据披露限制", "保密"},
		{"其他安排", "双方友好协商后续事项", "一般条款"},
	}
	for _, tc := range cases {
		if got := ClassifyClause(tc.title, tc.text); got != tc.want {
			t.Errorf("ClassifyClause(%q,%q) = %q, want %q", tc.title, tc.text, got, tc.want)
		}
	}
}

func TestSuggestDueDateDeterministic(t *testing.T) {
	base := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	d1 := SuggestDueDate(base, "违约责任", "滞纳金赔偿")
	d2 := SuggestDueDate(base, "违约责任", "滞纳金赔偿")
	if !d1.Equal(d2) {
		t.Fatalf("mock suggestion not deterministic: %s vs %s", d1, d2)
	}
	gotDays := int(d1.Sub(base).Hours() / 24)
	if gotDays != CategoryLeadDays("违约") {
		t.Fatalf("lead days = %d, want %d", gotDays, CategoryLeadDays("违约"))
	}
	if d1.Hour() != 18 {
		t.Fatalf("due time = %d, want 18:00 alignment", d1.Hour())
	}
}
