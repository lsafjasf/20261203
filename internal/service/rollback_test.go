package service

import (
	"testing"

	"specdiff/internal/model"
)

func TestRollbackRestoresHistoricalDiffSnapshot(t *testing.T) {
	svc, dataDir := newTestService(t)
	first, err := svc.Compare(CompareRequest{
		ProductID:     "prod-atlas",
		BaselineID:    "baseline-nova-manual",
		SpecVersionID: "spec-2026.11",
	})
	if err != nil {
		t.Fatalf("compare current spec: %v", err)
	}
	if first.Snapshot == nil {
		t.Fatal("expected initial snapshot")
	}
	oldSnapshotID := first.Snapshot.ID

	if _, err := svc.UpdateSpec(); err != nil {
		t.Fatalf("update spec: %v", err)
	}
	if _, err := svc.RegenerateBaseline("baseline-nova-generated", RegenerateBaselineRequest{
		SpecVersionID: "spec-2026.12",
	}); err != nil {
		t.Fatalf("regenerate baseline: %v", err)
	}
	newer, err := svc.Compare(CompareRequest{
		ProductID:     "prod-atlas",
		BaselineID:    "baseline-nova-generated",
		SpecVersionID: "spec-2026.12",
	})
	if err != nil {
		t.Fatalf("compare next spec: %v", err)
	}
	if newer.Snapshot == nil || newer.Snapshot.ID == oldSnapshotID {
		t.Fatalf("expected a new snapshot for next spec: %+v", newer.Snapshot)
	}

	loaded, err := svc.Compare(CompareRequest{
		ProductID:     "prod-atlas",
		BaselineID:    "baseline-nova-manual",
		SpecVersionID: "spec-2026.11",
		SnapshotID:    oldSnapshotID,
	})
	if err != nil {
		t.Fatalf("load historical snapshot: %v", err)
	}
	if loaded.ID != oldSnapshotID {
		t.Fatalf("expected exact historical snapshot %s, got %s", oldSnapshotID, loaded.ID)
	}

	action, err := svc.RollbackSpec()
	if err != nil {
		t.Fatalf("rollback spec: %v", err)
	}
	if action.Runtime.ActiveSpecVersionID != "spec-2026.11" {
		t.Fatalf("expected rollback to 2026.11, got %s", action.Runtime.ActiveSpecVersionID)
	}
	if len(action.Event.RestoredDiffIDs) != 1 || action.Event.RestoredDiffIDs[0] != oldSnapshotID {
		t.Fatalf("rollback did not restore old diff: %+v", action.Event.RestoredDiffIDs)
	}

	restored, err := svc.Compare(CompareRequest{
		ProductID:     "prod-atlas",
		BaselineID:    "baseline-nova-manual",
		SpecVersionID: "spec-2026.11",
	})
	if err != nil {
		t.Fatalf("compare after rollback: %v", err)
	}
	if restored.ID != oldSnapshotID || !restored.Restored || restored.RestoredEvent != action.Event.ID {
		t.Fatalf("expected restored historical snapshot, got %+v", restored)
	}

	history := svc.History("", "")
	if len(history) < 2 {
		t.Fatalf("expected both historical diffs, got %d", len(history))
	}
	persisted := readJSONFile[[]model.DiffSnapshot](t, dataDir, "diffs.json")
	if len(persisted) < 2 {
		t.Fatalf("expected immutable diff history in JSON, got %d", len(persisted))
	}
}
