// Package suggest is a purely local mock that proposes issue category and
// severity from review-comment text. It performs no network calls; teams can
// replace it with a real model behind the same Sugger interface.
package suggest

import (
	"strings"

	"codereview/internal/models"
)

// Categories exposed to the review UI.
var Categories = []string{
	"bug", "security", "performance", "style",
	"maintainability", "test", "documentation", "question",
}

// Severities in ascending urgency order.
var Severities = []string{"info", "low", "medium", "high", "critical"}

type rule struct {
	keywords []string
	category string
	severity string
}

// Ordered most-specific first; the first matching rule wins, later rules
// provide fallback scores so multiple signals can raise severity.
var rules = []rule{
	{[]string{"sql injection", "xss", "csrf", "credential", "secret", "auth bypass", "rce", "vulnerab"}, "security", "critical"},
	{[]string{"panic", "nil pointer", "data race", "deadlock", "crash", "off-by-one", "leak"}, "bug", "high"},
	{[]string{"bug", "incorrect", "wrong", "fails", "error handling", "edge case"}, "bug", "medium"},
	{[]string{"slow", "latency", "alloc", "memory", "n+1", "complexity", "inefficient", "hot path"}, "performance", "medium"},
	{[]string{"test", "coverage", "flaky", "mock"}, "test", "low"},
	{[]string{"doc", "comment", "readme", "typo"}, "documentation", "info"},
	{[]string{"rename", "format", "lint", "naming", "whitespace", "gofmt"}, "style", "info"},
	{[]string{"refactor", "duplicate", "coupling", "abstraction", "hardcode", "dead code"}, "maintainability", "low"},
	{[]string{"why", "clarify", "question", "confirm", "understand"}, "question", "info"},
}

var severityRank = map[string]int{
	"info": 0, "low": 1, "medium": 2, "high": 3, "critical": 4,
}

// Suggestion is the mock result for one comment.
type Suggestion struct {
	Category string
	Severity string
	Matched  []string
}

// Suggester is the interface consumed by the scanner.
type Suggester interface {
	Suggest(thread models.Thread) Suggestion
	Merge(a, b Suggestion) Suggestion
}

// MockSuggester implements Suggester with deterministic local rules.
type MockSuggester struct{}

// New returns the default mock suggester.
func New() MockSuggester { return MockSuggester{} }

// Suggest derives category/severity from comment body plus file hints.
func (MockSuggester) Suggest(thread models.Thread) Suggestion {
	text := strings.ToLower(thread.Body + " " + thread.File)

	category := "question"
	severity := "info"
	var matched []string

	for _, r := range rules {
		for _, kw := range r.keywords {
			if strings.Contains(text, kw) {
				matched = append(matched, kw)
				if len(matched) == 1 || category == "question" {
					category = r.category
				}
				if severityRank[r.severity] > severityRank[severity] {
					severity = r.severity
				}
				break
			}
		}
	}

	// File-level hints lift severity without replacing a stronger category.
	if strings.Contains(text, "_test.go") && severityRank[severity] < severityRank["low"] {
		severity = "low"
	}
	if len(matched) == 0 {
		category = "maintainability"
	}
	return Suggestion{Category: category, Severity: severity, Matched: matched}
}

// Merge combines two suggestions for threads on the same location:
// the higher severity wins and matched keywords are unioned.
func (MockSuggester) Merge(a, b Suggestion) Suggestion {
	out := Suggestion{
		Category: a.Category,
		Severity: a.Severity,
		Matched:  append(append([]string{}, a.Matched...), b.Matched...),
	}
	if severityRank[b.Severity] > severityRank[out.Severity] {
		out.Severity = b.Severity
		out.Category = b.Category
	}
	seen := map[string]bool{}
	uniq := out.Matched[:0]
	for _, kw := range out.Matched {
		if !seen[kw] {
			seen[kw] = true
			uniq = append(uniq, kw)
		}
	}
	out.Matched = uniq
	return out
}
