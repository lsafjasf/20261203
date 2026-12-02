package service

import (
	"os"
	"path/filepath"
	"testing"

	"configservice/internal/domain"
	"configservice/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	svc := New(st)
	if err := svc.SeedIfEmpty(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	svc.testDataDir = dir
	return svc
}

func TestUpdateRecomputesImpactAlongGraph(t *testing.T) {
	svc := newTestService(t)
	newDefault := "off"
	result, err := svc.Update(UpdateRequest{
		Key:          "feature.flag",
		DefaultValue: &newDefault,
		Reason:       "flip default",
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}

	if result.Item.Version != 2 {
		t.Fatalf("version = %d, want 2", result.Item.Version)
	}
	report := result.Report
	if len(report.Affected) < 2 {
		t.Fatalf("expected downstream impact, got %v", report.Affected)
	}
	rootImpact := report.Items["feature.flag"]
	if rootImpact.Risks.Startup != domain.RiskHigh {
		t.Fatalf("startup risk = %s, want high", rootImpact.Risks.Startup)
	}
	if len(rootImpact.DefaultImpacts) == 0 {
		t.Fatal("expected local mock default-value examples")
	}
	downstream := report.Items["auth.mode"]
	if downstream == nil || downstream.Risks.Startup == domain.RiskNone {
		t.Fatal("downstream startup risk should propagate along the graph")
	}

	latest, err := svc.LatestReport()
	if err != nil || latest.ID != report.ID {
		t.Fatalf("latest report not persisted: %v", err)
	}
}

func TestAcceptancePersistsAndReverts(t *testing.T) {
	svc := newTestService(t)
	acceptance, err := svc.Accept(AcceptRequest{
		ItemKey: "auth.mode", AcceptedBy: "tester", Reason: "reviewed",
	})
	if err != nil {
		t.Fatalf("accept: %v", err)
	}

	_, active, err := svc.ActiveAcceptance("auth.mode", acceptance.ItemVersion)
	if err != nil || !active {
		t.Fatalf("expected active acceptance: %v", err)
	}

	if _, err := svc.Recompute([]string{"auth.mode"}, "test-recompute"); err != nil {
		t.Fatalf("recompute: %v", err)
	}
	_, active, err = svc.ActiveAcceptance("auth.mode", acceptance.ItemVersion)
	if err != nil || !active {
		t.Fatal("acceptance must survive impact recomputation")
	}

	reverted, err := svc.RevertAcceptance(acceptance.ID)
	if err != nil || !reverted.Reverted {
		t.Fatalf("revert failed: %v", err)
	}
	_, active, err = svc.ActiveAcceptance("auth.mode", acceptance.ItemVersion)
	if err != nil || active {
		t.Fatal("reverted acceptance must no longer be active")
	}
}

func TestRollbackValidatesEachFieldAndApplies(t *testing.T) {
	svc := newTestService(t)
	original, _ := svc.Item("storage.backend")

	newValue := "s3"
	if _, err := svc.Update(UpdateRequest{
		Key: "storage.backend", CurrentValue: &newValue,
	}); err != nil {
		t.Fatalf("update: %v", err)
	}

	plan, err := svc.PrepareRollback(RollbackPlanRequest{
		ItemKey: "storage.backend", TargetVersion: 1,
	})
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	foundDifference := false
	for _, check := range plan.Checks {
		if check.Field == "currentValue" && !check.Matches {
			foundDifference = true
			if check.RollbackValue != original.CurrentValue {
				t.Fatalf("rollback value = %q, want %q", check.RollbackValue, original.CurrentValue)
			}
		}
	}
	if !foundDifference {
		t.Fatal("expected at least one field-level difference before rollback")
	}

	result, err := svc.ApplyRollback(plan)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if result.Item.CurrentValue != original.CurrentValue {
		t.Fatalf("current = %q, want restored %q", result.Item.CurrentValue, original.CurrentValue)
	}

	rollbacks, err := svc.Rollbacks()
	if err != nil || len(rollbacks) != 1 || !rollbacks[0].Applied {
		t.Fatalf("rollback record not synced: %v %v", rollbacks, err)
	}

	itemsFile := filepath.Join(svc.testDataDir, itemsFile)
	if _, err := os.Stat(itemsFile); err != nil {
		t.Fatalf("items json missing: %v", err)
	}
}

func TestRollbackRejectsStaleFromVersion(t *testing.T) {
	svc := newTestService(t)
	newValue := "s3"
	if _, err := svc.Update(UpdateRequest{
		Key: "storage.backend", CurrentValue: &newValue,
	}); err != nil {
		t.Fatalf("update: %v", err)
	}
	plan, err := svc.PrepareRollback(RollbackPlanRequest{
		ItemKey: "storage.backend", TargetVersion: 1,
	})
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	other := "local-encrypted"
	if _, err := svc.Update(UpdateRequest{
		Key: "storage.backend", CurrentValue: &other,
	}); err != nil {
		t.Fatalf("second update: %v", err)
	}
	if _, err := svc.ApplyRollback(plan); err == nil {
		t.Fatal("expected stale rollback plan to be rejected")
	}
}

func TestCycleChangeIsRefused(t *testing.T) {
	svc := newTestService(t)
	cycleDeps := []string{"worker.parallelism"}
	if _, err := svc.Update(UpdateRequest{
		Key: "storage.backend", DependsOn: &cycleDeps,
	}); err == nil {
		t.Fatal("expected cycle-creating dependency change to be refused")
	}
}
