package service

import (
	"testing"

	"specdiff/internal/model"
)

func TestSpecUpdateExpiresOnlyAffectedConclusions(t *testing.T) {
	svc, dataDir := newTestService(t)
	warranty, err := svc.CreateConclusion(ConclusionRequest{
		ProductID:     "prod-atlas",
		BaselineID:    "baseline-nova-manual",
		SpecVersionID: "spec-2026.11",
		FieldKey:      "warranty",
		Verdict:       "confirmed_diff",
		Note:          "保修单位需要统一",
	})
	if err != nil {
		t.Fatalf("create warranty conclusion: %v", err)
	}
	display, err := svc.CreateConclusion(ConclusionRequest{
		ProductID:     "prod-atlas",
		BaselineID:    "baseline-nova-manual",
		SpecVersionID: "spec-2026.11",
		FieldKey:      "display_size",
		Verdict:       "not_a_diff",
		Note:          "屏幕尺寸口径一致",
	})
	if err != nil {
		t.Fatalf("create display conclusion: %v", err)
	}

	action, err := svc.UpdateSpec()
	if err != nil {
		t.Fatalf("update spec: %v", err)
	}
	if action.Runtime.ActiveSpecVersionID != "spec-2026.12" {
		t.Fatalf("expected active 2026.12, got %s", action.Runtime.ActiveSpecVersionID)
	}
	if len(action.Event.ExpiredConclusionIDs) != 1 || action.Event.ExpiredConclusionIDs[0] != warranty.ID {
		t.Fatalf("expected only warranty conclusion to expire, got %+v", action.Event.ExpiredConclusionIDs)
	}

	states := make(map[string]model.Conclusion)
	for _, conclusion := range svc.Conclusions() {
		states[conclusion.FieldKey] = conclusion
	}
	if states["warranty"].State != "expired" || states["warranty"].ExpiredReason == "" {
		t.Fatalf("warranty should be expired: %+v", states["warranty"])
	}
	if states["display_size"].State != "active" || states["display_size"].ID != display.ID {
		t.Fatalf("unaffected display conclusion should stay active: %+v", states["display_size"])
	}

	persisted := readJSONFile[[]model.Conclusion](t, dataDir, "conclusions.json")
	if len(persisted) != 2 {
		t.Fatalf("expected two conclusions in JSON file, got %d", len(persisted))
	}
}

func TestManualBaselineSurvivesRegeneration(t *testing.T) {
	svc, dataDir := newTestService(t)
	before := svc.Baselines()[0]
	result, err := svc.RegenerateBaseline("baseline-nova-manual", RegenerateBaselineRequest{
		SpecVersionID: "spec-2026.12",
	})
	if err != nil {
		t.Fatalf("regenerate manual baseline: %v", err)
	}
	if !result.Preserved {
		t.Fatalf("manual baseline should be preserved")
	}
	if result.Baseline.SpecVersionID != before.SpecVersionID || result.Baseline.Revision != before.Revision {
		t.Fatalf("manual baseline changed: before=%+v after=%+v", before, result.Baseline)
	}
	if result.Baseline.Values["battery_capacity"] != before.Values["battery_capacity"] {
		t.Fatalf("manual baseline values changed: before=%v after=%v", before.Values, result.Baseline.Values)
	}

	generated, err := svc.RegenerateBaseline("baseline-nova-generated", RegenerateBaselineRequest{
		SpecVersionID: "spec-2026.12",
	})
	if err != nil {
		t.Fatalf("regenerate generated baseline: %v", err)
	}
	if generated.Preserved || generated.Baseline.SpecVersionID != "spec-2026.12" || generated.Baseline.Revision < 2 {
		t.Fatalf("generated baseline should be refreshed: %+v", generated)
	}

	persisted := readJSONFile[[]model.Baseline](t, dataDir, "baselines.json")
	if len(persisted) != 3 {
		t.Fatalf("expected three baselines in JSON, got %d", len(persisted))
	}
}

func TestConflictDescriptionIsPersistedAndResolved(t *testing.T) {
	svc, dataDir := newTestService(t)
	conflict, err := svc.CreateConflict(ConflictRequest{
		ProductID:     "prod-atlas",
		BaselineID:    "baseline-nova-manual",
		SpecVersionID: "spec-2026.11",
		FieldKey:      "battery_capacity",
		Description:   "容量口径需要测试团队确认",
	})
	if err != nil {
		t.Fatalf("create conflict: %v", err)
	}
	if conflict.ID == "" || conflict.State != "open" {
		t.Fatalf("invalid conflict: %+v", conflict)
	}
	persisted := readJSONFile[[]model.Conflict](t, dataDir, "conflicts.json")
	if len(persisted) != 1 || persisted[0].Description != "容量口径需要测试团队确认" {
		t.Fatalf("conflict was not persisted: %+v", persisted)
	}
	resolved, err := svc.ResolveConflict(conflict.ID)
	if err != nil {
		t.Fatalf("resolve conflict: %v", err)
	}
	if resolved.State != "resolved" || resolved.ResolvedAt == "" {
		t.Fatalf("conflict not resolved: %+v", resolved)
	}
}
