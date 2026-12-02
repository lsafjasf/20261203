package graph

import (
	"errors"
	"testing"

	"configservice/internal/domain"
)

func TestTopoSortAndAffected(t *testing.T) {
	items := map[string]*domain.ConfigItem{
		"a": {Key: "a", DependsOn: nil},
		"b": {Key: "b", DependsOn: []string{"a"}},
		"c": {Key: "c", DependsOn: []string{"b"}},
		"d": {Key: "d", DependsOn: []string{"a"}},
	}
	g := Build(items)

	order, err := g.TopoSort()
	if err != nil {
		t.Fatalf("topo sort: %v", err)
	}
	position := map[string]int{}
	for index, key := range order {
		position[key] = index
	}
	if position["a"] > position["b"] || position["b"] > position["c"] {
		t.Fatalf("dependency order violated: %v", order)
	}

	affected := g.Affected("a")
	want := map[string]bool{"a": true, "b": true, "c": true, "d": true}
	if len(affected) != len(want) {
		t.Fatalf("affected = %v, want all four nodes", affected)
	}
	for _, key := range affected {
		if !want[key] {
			t.Fatalf("unexpected affected node %q", key)
		}
	}

	paths := g.PathsTo("a", "c")
	if len(paths) != 1 || len(paths[0]) != 3 || paths[0][0] != "a" || paths[0][2] != "c" {
		t.Fatalf("unexpected paths: %v", paths)
	}
}

func TestCycleRejected(t *testing.T) {
	items := map[string]*domain.ConfigItem{
		"a": {Key: "a", DependsOn: []string{"b"}},
		"b": {Key: "b", DependsOn: []string{"a"}},
	}
	_, err := Build(items).TopoSort()
	if !errors.Is(err, ErrCycle) {
		t.Fatalf("expected ErrCycle, got %v", err)
	}
}

func TestMissingDependencyRejected(t *testing.T) {
	items := map[string]*domain.ConfigItem{
		"a": {Key: "a", DependsOn: []string{"ghost"}},
	}
	if _, err := Build(items).TopoSort(); err == nil {
		t.Fatal("expected error for missing dependency")
	}
}
