package refactor

import (
	"context"
	"strings"
	"testing"
	"time"
)

func newTestPlan(t *testing.T) (*Store, *IncrementalUpdater, LocalMock, Plan, *Executor) {
	t.Helper()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mock := LocalMock{Version: "test"}
	planner := Planner{Analyzer: Analyzer{}, Mock: mock}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	plan, err := planner.Build(ctx, "plan-test", DemoGraph())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SavePlan(plan); err != nil {
		t.Fatal(err)
	}
	updater := NewIncrementalUpdater(DemoGraph())
	executor := NewExecutor(store, mock, updater)
	return store, updater, mock, plan, executor
}

func TestPlannerMergesAllEvidenceAndPassesSafety(t *testing.T) {
	_, _, _, plan, _ := newTestPlan(t)
	if len(plan.Analysis.Callers) != 3 {
		t.Fatalf("callers = %d, want 3", len(plan.Analysis.Callers))
	}
	if len(plan.Analysis.TestCoverage) != 3 {
		t.Fatalf("test coverage = %d, want 3", len(plan.Analysis.TestCoverage))
	}
	if len(plan.Analysis.SharedModules) != 2 {
		t.Fatalf("shared modules = %d, want 2", len(plan.Analysis.SharedModules))
	}
	if plan.Analysis.Strategy != "parallel-merge" || len(plan.Analysis.Sources) != 3 {
		t.Fatalf("analysis was not marked as a three-source parallel merge: %+v", plan.Analysis)
	}
	impacted := impactedIDs(plan.Analysis.ImpactedLocations)
	for _, id := range []string{"loc-invoice", "loc-discount", "loc-money", "loc-rounding"} {
		if !contains(impacted, id) {
			t.Errorf("impacted locations missing %s: %v", id, impacted)
		}
	}
	if len(plan.Recommendations) != 3 {
		t.Fatalf("recommendations = %d, want 3", len(plan.Recommendations))
	}
	if len(plan.ValidationOrder) != 3 {
		t.Fatalf("validation order = %d, want 3", len(plan.ValidationOrder))
	}
	for _, validation := range plan.ValidationOrder {
		if !strings.HasPrefix(validation.Source, "local-mock") {
			t.Errorf("validation %s did not come from local mock: %q", validation.ID, validation.Source)
		}
	}
	report := ValidateSafety(plan)
	if !report.OK {
		t.Fatalf("safety report failed: %+v", report)
	}
}

func TestSafetyRejectsMissingEvidenceAndOutOfScopeUpdates(t *testing.T) {
	_, _, _, plan, _ := newTestPlan(t)
	missingShared := clone(plan)
	missingShared.Analysis.SharedModules = nil
	if report := ValidateSafety(missingShared); report.OK || checkPassed(report, "shared-module-analysis") {
		t.Fatal("safety must reject plans without shared-module analysis")
	}

	badScope := clone(plan)
	badScope.Steps[0].AffectedLocationIDs = append(badScope.Steps[0].AffectedLocationIDs, "loc-unknown")
	if report := ValidateSafety(badScope); report.OK || checkPassed(report, "incremental-impact-scope") {
		t.Fatal("safety must reject code updates outside analyzed impact scope")
	}
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func checkPassed(report SafetyReport, name string) bool {
	for _, check := range report.Checks {
		if check.Name == name {
			return check.Passed
		}
	}
	return false
}
