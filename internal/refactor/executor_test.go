package refactor

import (
	"context"
	"testing"
)

func TestFailureRestoresCheckpointAndResumeReusesConfirmedSteps(t *testing.T) {
	store, updater, _, plan, executor := newTestPlan(t)
	ctx := context.Background()

	failed, err := executor.Execute(ctx, plan.ID, RunOptions{FailAtStepID: "step-verify-callers"})
	if err != nil {
		t.Fatal(err)
	}
	if failed.Status != StatusFailed || failed.FailedStepID != "step-verify-callers" {
		t.Fatalf("unexpected failed run: %+v", failed)
	}
	if failed.RollbackPointID == "" || failed.CheckpointStepID != "step-verify-callers" {
		t.Fatalf("missing rollback metadata: %+v", failed)
	}
	state, err := store.GetPlan(plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if state.LastConfirmed != 3 || state.CurrentStepID != "step-verify-callers" {
		t.Fatalf("wrong checkpoint state: last=%d current=%s", state.LastConfirmed, state.CurrentStepID)
	}
	for i := 0; i < 3; i++ {
		if state.Steps[i].Status != StepConfirmed {
			t.Errorf("step %s = %s, want confirmed", state.Steps[i].ID, state.Steps[i].Status)
		}
	}
	if state.Steps[3].Status != StepFailed {
		t.Errorf("failing step = %s, want failed", state.Steps[3].Status)
	}
	if got := len(store.Snapshots(plan.ID)); got != 4 {
		t.Errorf("dependency snapshots = %d, want 4", got)
	}
	rollbacks := store.Rollbacks(plan.ID)
	if len(rollbacks) != 4 || rollbacks[3].Status != "restored" {
		t.Fatalf("rollback points not persisted correctly: %+v", rollbacks)
	}
	tasks := store.Verifications(plan.ID)
	if len(tasks) != 2 || tasks[1].Status != "failed" {
		t.Fatalf("verification tasks not persisted correctly: %+v", tasks)
	}

	reloaded, err := NewStore(store.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Rollbacks(plan.ID)) != 4 || len(reloaded.Verifications(plan.ID)) != 2 {
		t.Fatal("JSON files did not survive store reload")
	}

	resumed, err := executor.Execute(ctx, plan.ID, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Status != StatusCompleted {
		t.Fatalf("resume status = %s, want completed", resumed.Status)
	}
	wantReused := []string{"step-shared", "step-verify-shared", "step-target"}
	if len(resumed.ConfirmedReused) != 3 {
		t.Fatalf("confirmed reused = %v, want %v", resumed.ConfirmedReused, wantReused)
	}
	for i, id := range wantReused {
		if resumed.ConfirmedReused[i] != id {
			t.Errorf("confirmed reused[%d] = %s, want %s", i, resumed.ConfirmedReused[i], id)
		}
	}
	for _, step := range resumed.Steps {
		if contains(wantReused, step.StepID) {
			t.Errorf("confirmed step %s was replayed", step.StepID)
		}
	}
	if got := len(store.IdempotencyRecords(plan.ID)); got != 1 {
		t.Errorf("idempotency records = %d, want 1", got)
	}

	before := updater.Snapshot()
	again, err := executor.Execute(ctx, plan.ID, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if again.Status != StatusCompleted || len(again.Steps) != 0 || len(again.ConfirmedReused) != 6 {
		t.Fatalf("completed plan executed again: %+v", again)
	}
	after := updater.Snapshot()
	for id, revision := range before {
		if after[id] != revision {
			t.Errorf("completed step recomputed %s: %d -> %d", id, revision, after[id])
		}
	}
}

func TestExternalResultIsNotSubmittedTwiceAfterRollback(t *testing.T) {
	store, _, _, plan, executor := newTestPlan(t)
	ctx := context.Background()
	failed, err := executor.Execute(ctx, plan.ID, RunOptions{FailAtStepID: "step-external-preview"})
	if err != nil {
		t.Fatal(err)
	}
	if failed.Status != StatusFailed || failed.FailedStepID != "step-external-preview" {
		t.Fatalf("unexpected failed run: %+v", failed)
	}
	records := store.IdempotencyRecords(plan.ID)
	if len(records) != 1 || records[0].Status != "completed" {
		t.Fatalf("external result was not persisted: %+v", records)
	}
	firstCreated := records[0].CreatedAt

	resumed, err := executor.Execute(ctx, plan.ID, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Status != StatusCompleted {
		t.Fatalf("resume status = %s, want completed", resumed.Status)
	}
	records = store.IdempotencyRecords(plan.ID)
	if len(records) != 1 {
		t.Fatalf("idempotency records = %d, want 1", len(records))
	}
	if !records[0].CreatedAt.Equal(firstCreated) {
		t.Fatal("external mock was called again instead of reusing the stored result")
	}
	if resumed.Steps[0].StepID != "step-external-preview" || resumed.Steps[0].Message != "reused completed idempotent external result" {
		t.Fatalf("external step did not report idempotent reuse: %+v", resumed.Steps[0])
	}
}

func TestRollbackRestoresUnconfirmedCodeRevisions(t *testing.T) {
	_, updater, _, plan, executor := newTestPlan(t)
	ctx := context.Background()
	initialTarget := unitByID(updater.Units(), "loc-invoice")
	failed, err := executor.Execute(ctx, plan.ID, RunOptions{FailAtStepID: "step-target"})
	if err != nil {
		t.Fatal(err)
	}
	if failed.Status != StatusFailed {
		t.Fatalf("status = %s, want failed", failed.Status)
	}
	revisions := revisionMap(updater.Units())
	if revisions["loc-money"] != 2 || revisions["loc-rounding"] != 2 {
		t.Errorf("confirmed shared updates were not preserved: %v", revisions)
	}
	if revisions["loc-invoice"] != 1 || revisions["loc-discount"] != 1 {
		t.Errorf("unconfirmed target updates were not restored: %v", revisions)
	}
	if restoredTarget := unitByID(updater.Units(), "loc-invoice"); restoredTarget.Hash != initialTarget.Hash {
		t.Errorf("code hash was not restored: got %s, want %s", restoredTarget.Hash, initialTarget.Hash)
	}
	_, err = executor.Execute(ctx, plan.ID, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	revisions = revisionMap(updater.Units())
	if revisions["loc-invoice"] != 2 || revisions["loc-discount"] != 2 {
		t.Errorf("target was recomputed more than once: %v", revisions)
	}
}

func revisionMap(units []CodeUnit) map[string]int {
	out := make(map[string]int, len(units))
	for _, unit := range units {
		out[unit.ID] = unit.Revision
	}
	return out
}

func unitByID(units []CodeUnit, id string) CodeUnit {
	for _, unit := range units {
		if unit.ID == id {
			return unit
		}
	}
	return CodeUnit{}
}
