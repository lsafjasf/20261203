package mockgen

import (
	"testing"
)

func TestInsightDeterministicAndLocal(t *testing.T) {
	first := Insight("A", "internal/service/order.go", 12, 3)
	second := Insight("A", "internal/service/order.go", 12, 3)

	if first.Source != "local-mock:v1" {
		t.Fatalf("source = %q", first.Source)
	}
	if first.Purpose == "" || len(first.AffectedModules) == 0 {
		t.Fatalf("insight must be populated: %+v", first)
	}
	if first.Purpose != second.Purpose {
		t.Fatal("purpose must be deterministic for identical input")
	}
	if !equalStrings(first.AffectedModules, second.AffectedModules) {
		t.Fatal("affected modules must be deterministic")
	}

	changed := Insight("M", "internal/service/order.go", 12, 3)
	if changed.Purpose == first.Purpose {
		t.Fatal("different change types must produce different purposes")
	}
}

func TestAffectedModulesRootFile(t *testing.T) {
	insight := Insight("M", "main.go", 1, 1)
	if !contains(insight.AffectedModules, "root") {
		t.Fatalf("root file should map to root module, got %v", insight.AffectedModules)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
