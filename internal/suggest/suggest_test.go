package suggest

import (
	"testing"

	"codereview/internal/models"
)

func TestSuggestRules(t *testing.T) {
	sg := New()
	cases := []struct {
		body     string
		category string
		severity string
	}{
		{"SQL injection in login query", "security", "critical"},
		{"nil pointer panic on empty list", "bug", "high"},
		{"slow hot path with too much alloc", "performance", "medium"},
		{"please rename this var for naming consistency", "style", "info"},
		{"something vague with no signal at all", "maintainability", "info"},
	}
	for _, tc := range cases {
		got := sg.Suggest(models.Thread{Body: tc.body, File: "x.go"})
		if got.Category != tc.category || got.Severity != tc.severity {
			t.Errorf("body %q => %s/%s, want %s/%s",
				tc.body, got.Category, got.Severity, tc.category, tc.severity)
		}
	}
}

func TestSuggestMergeTakesHigherSeverity(t *testing.T) {
	sg := New()
	merged := sg.Merge(
		Suggestion{Category: "question", Severity: "info"},
		Suggestion{Category: "security", Severity: "critical"},
	)
	if merged.Severity != "critical" || merged.Category != "security" {
		t.Fatalf("unexpected merge result: %+v", merged)
	}
	again := sg.Merge(merged, Suggestion{Category: "style", Severity: "low"})
	if again.Severity != "critical" {
		t.Fatalf("lower severity must not downgrade: %+v", again)
	}
}
