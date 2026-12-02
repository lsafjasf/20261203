package graph

import (
	"testing"
	"time"

	"branchd/internal/domain"
)

func callWithEffect(branchID string, createdAt time.Time, key, content string) domain.ToolCall {
	effect := domain.SideEffect{
		ID:        domain.NewID("eff"),
		Kind:      "file_write",
		Target:    key,
		EffectKey: "write:" + key,
		Content:   content,
		CreatedAt: createdAt,
	}
	return domain.ToolCall{
		ID:          domain.NewID("call"),
		BranchID:    branchID,
		Tool:        "mock.writer",
		CreatedAt:   createdAt,
		Status:      "succeeded",
		SideEffects: []domain.SideEffect{effect},
	}
}

func TestAnalyzeMergeDetectsSharedSideEffectConflict(t *testing.T) {
	base := time.Now().Add(-3 * time.Hour)
	mid := time.Now().Add(-2 * time.Hour)
	late := time.Now().Add(-time.Hour)

	branches := []domain.Branch{
		makeBranch("root", ""),
		makeBranch("a", "root"),
		makeBranch("b", "root"),
	}
	calls := []domain.ToolCall{
		callWithEffect("root", base, "config.json", "v0"),
		callWithEffect("a", mid, "config.json", "from-a"),
		callWithEffect("b", late, "config.json", "from-b"),
	}
	g := New(branches, nil)

	analysis := g.AnalyzeMerge("a", "b", "root", "merge1", "s1", calls)
	if len(analysis.SharedKeys) != 1 {
		t.Fatalf("shared keys = %v, want one", analysis.SharedKeys)
	}
	if len(analysis.Conflicts) != 1 {
		t.Fatalf("conflicts = %d, want 1", len(analysis.Conflicts))
	}
	conflict := analysis.Conflicts[0]
	if conflict.SourceValue != "from-a" || conflict.TargetValue != "from-b" {
		t.Fatalf("unexpected conflict values: %+v", conflict)
	}
}

func TestAnalyzeMergeNoConflictWhenIdentical(t *testing.T) {
	now := time.Now()
	branches := []domain.Branch{
		makeBranch("root", ""),
		makeBranch("a", "root"),
		makeBranch("b", "root"),
	}
	calls := []domain.ToolCall{
		callWithEffect("a", now, "doc.md", "same"),
		callWithEffect("b", now.Add(time.Minute), "doc.md", "same"),
	}
	g := New(branches, nil)
	analysis := g.AnalyzeMerge("a", "b", "root", "merge1", "s1", calls)
	if len(analysis.Conflicts) != 0 {
		t.Fatalf("conflicts = %d, want 0", len(analysis.Conflicts))
	}
	if len(analysis.SourceOnly) != 0 || len(analysis.TargetOnly) != 0 {
		t.Fatalf("shared key leaked into only-lists: %+v", analysis)
	}
}

func TestLatestEffectWinsWithinBranch(t *testing.T) {
	now := time.Now()
	branches := []domain.Branch{makeBranch("root", "")}
	calls := []domain.ToolCall{
		callWithEffect("root", now, "f", "old"),
		callWithEffect("root", now.Add(time.Hour), "f", "new"),
	}
	g := New(branches, nil)
	summary := g.EffectsForBranch("root", calls)
	if got := summary["write:f"].Content; got != "new" {
		t.Fatalf("content = %q, want newest", got)
	}
}
