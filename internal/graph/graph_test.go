package graph

import (
	"testing"
	"time"

	"branchd/internal/domain"
)

func makeBranch(id, parent string) domain.Branch {
	return domain.Branch{ID: id, ParentID: parent, SessionID: "s1", Name: id}
}

func TestMergeBaseForkTree(t *testing.T) {
	branches := []domain.Branch{
		makeBranch("root", ""),
		makeBranch("a", "root"),
		makeBranch("b", "root"),
		makeBranch("a1", "a"),
	}
	g := New(branches, nil)

	base, lows, ok := g.MergeBase("a1", "b")
	if !ok {
		t.Fatal("expected a merge base")
	}
	if base != "root" {
		t.Fatalf("base = %q, want root", base)
	}
	if len(lows) != 1 || lows[0] != "root" {
		t.Fatalf("lows = %v, want [root]", lows)
	}
}

func TestTopological(t *testing.T) {
	branches := []domain.Branch{
		makeBranch("root", ""),
		makeBranch("a", "root"),
		makeBranch("b", "a"),
	}
	g := New(branches, nil)
	order, err := g.Topological()
	if err != nil {
		t.Fatal(err)
	}
	position := map[string]int{}
	for i, id := range order {
		position[id] = i
	}
	if position["root"] >= position["a"] || position["a"] >= position["b"] {
		t.Fatalf("bad order: %v", order)
	}
}

func TestAncestorsIncludeResolvedMerges(t *testing.T) {
	branches := []domain.Branch{
		makeBranch("root", ""),
		makeBranch("a", "root"),
		makeBranch("b", "root"),
	}
	now := time.Now()
	merges := []domain.MergeEdge{
		{ID: "m1", SourceID: "a", TargetID: "b", Status: "resolved",
			ResolvedAt: &now, SessionID: "s1"},
		{ID: "m2", SourceID: "b", TargetID: "a", Status: "pending", SessionID: "s1"},
	}
	g := New(branches, merges)

	ancestors := g.Ancestors("b")
	if !ancestors["a"] {
		t.Fatal("resolved merge source should be an ancestor")
	}

	ancestorsA := g.Ancestors("a")
	if ancestorsA["b"] {
		t.Fatal("pending merge must not contribute ancestry")
	}
}
