package scenario

import (
	"testing"

	"storycards/internal/domain"
)

func TestRebuildChangedOnlyBumpsChangedCriteria(t *testing.T) {
	acs := []domain.AcceptanceCriteria{
		{ID: "ac1", Text: "条件一", Priority: "P1"},
		{ID: "ac2", Text: "条件二", Priority: "P2"},
	}
	initial := RebuildChanged(nil, acs)
	if len(initial) != 2 {
		t.Fatalf("want 2 scenarios, got %d", len(initial))
	}

	next := []domain.AcceptanceCriteria{
		{ID: "ac1", Text: "条件一（修订）", Priority: "P1"},
		{ID: "ac2", Text: "条件二", Priority: "P2"},
		{ID: "ac3", Text: "条件三", Priority: "P3"},
	}
	rebuilt := RebuildChanged(initial, next)
	byAC := map[string]domain.Scenario{}
	for _, sc := range rebuilt {
		byAC[sc.ACID] = sc
	}
	if byAC["ac1"].Version != 2 || !byAC["ac1"].Recomputed {
		t.Fatalf("ac1 changed, expect v2 recomputed: %+v", byAC["ac1"])
	}
	if byAC["ac2"].Version != 1 || byAC["ac2"].Recomputed {
		t.Fatalf("ac2 unchanged, expect v1 untouched: %+v", byAC["ac2"])
	}
	if byAC["ac3"].Version != 1 || byAC["ac3"].Recomputed {
		t.Fatalf("ac3 new, expect v1 not recomputed: %+v", byAC["ac3"])
	}

	// A removed criterion drops its scenario.
	shrunk := RebuildChanged(rebuilt, next[:2])
	if len(shrunk) != 2 {
		t.Fatalf("removed criterion should drop scenario, got %d", len(shrunk))
	}
}
