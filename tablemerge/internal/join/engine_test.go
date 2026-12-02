package join

import (
	"testing"

	"tablemerge/internal/mock"
	"tablemerge/internal/model"
)

func TestDefaultMappingsRetainBothSidesOnCollision(t *testing.T) {
	left, right := mock.LoadTables()
	mappings := DefaultMappings(left, right)

	aliases := map[string]model.FieldMapping{}
	for _, m := range mappings {
		aliases[m.OutputAlias] = m
	}
	l, lok := aliases["customers_created_at"]
	r, rok := aliases["orders_created_at"]
	if !lok || !rok || !l.Collision || !r.Collision {
		t.Fatalf("colliding created_at must be retained from both sides: %+v %+v", l, r)
	}
	if r.Side != "both" {
		t.Fatalf("right colliding mapping side should be both, got %q", r.Side)
	}
}

func TestRecomputeProtectsConfirmedTransform(t *testing.T) {
	left, right := mock.LoadTables()
	mappings := DefaultMappings(left, right)
	for i := range mappings {
		if mappings[i].OutputAlias == "name" {
			mappings[i].Confirmed = true
			mappings[i].Transform = model.Transform{Kind: "upper"}
		}
	}

	// Recompute after a key change: confirmed transform must survive.
	got := RecomputeMappings(left, right, mappings)
	for _, m := range got {
		if m.OutputAlias == "name" {
			if !m.Confirmed || m.Transform.Kind != "upper" {
				t.Fatalf("confirmed transform was overwritten: %+v", m)
			}
			return
		}
	}
	t.Fatal("confirmed mapping missing after recompute")
}

func TestExecuteLeftJoinRowsAndOverrideDetection(t *testing.T) {
	left, right := mock.LoadTables()
	mappings := DefaultMappings(left, right)
	res := Execute(left, right, []string{"id"}, []string{"customer_id"}, "left", mappings)

	// 4 matched pairs (customer 1 fans out to 2 orders) + customer 4 unmatched
	if len(res.Rows) != 5 {
		t.Fatalf("expected 5 left-join rows, got %d", len(res.Rows))
	}
	if res.LostRightRows != 2 {
		t.Fatalf("expected 2 lost right rows (null + unmatched), got %d", res.LostRightRows)
	}
	if res.DuplicateGroups != 1 {
		t.Fatalf("expected 1 fan-out duplicate group, got %d", res.DuplicateGroups)
	}
	if len(res.OverriddenFields) == 0 {
		t.Fatal("created_at same-name override risk must be detected")
	}
}

func TestExecuteInnerJoinDropsUnmatched(t *testing.T) {
	left, right := mock.LoadTables()
	mappings := DefaultMappings(left, right)
	res := Execute(left, right, []string{"id"}, []string{"customer_id"}, "inner", mappings)
	if len(res.Rows) != 4 || res.LostLeftRows != 1 || res.LostRightRows != 2 {
		t.Fatalf("unexpected inner join result: %+v", res)
	}
}

func TestApplyTransform(t *testing.T) {
	if got := ApplyTransform("ada", "upper"); got != "ADA" {
		t.Fatalf("upper transform failed: %v", got)
	}
	if got := ApplyTransform(3, "lower"); got != 3 {
		t.Fatalf("non-string values must pass through: %v", got)
	}
}
