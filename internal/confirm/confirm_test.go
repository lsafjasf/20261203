package confirm_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"toolconfirm/internal/archive"
	"toolconfirm/internal/confirm"
	"toolconfirm/internal/plan"
)

func newTestStore(t *testing.T, now time.Time) (*confirm.Store, *atomic.Int64) {
	t.Helper()
	var executions atomic.Int64
	executor := func(p plan.Plan) map[string]any {
		executions.Add(1)
		return map[string]any{"tool": p.Tool, "status": "simulated-ok"}
	}
	store := confirm.NewStore(nil, executor).
		WithClock(func() time.Time { return now }).
		WithTTL(time.Minute)
	return store, &executions
}

func TestConcurrentSubmitReusesPendingConfirmation(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	store, _ := newTestStore(t, now)

	const goroutines = 32
	var wg sync.WaitGroup
	ids := make(chan string, goroutines)
	start := make(chan struct{})

	for range goroutines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			c, err := store.Submit(context.Background(), "delete_file", map[string]any{"path": "/tmp/a.txt"})
			if err != nil {
				t.Errorf("Submit: %v", err)
				return
			}
			ids <- c.ID
		}()
	}
	close(start)
	wg.Wait()
	close(ids)

	unique := map[string]bool{}
	for id := range ids {
		unique[id] = true
	}
	if len(unique) != 1 {
		t.Fatalf("got %d distinct confirmations, want exactly 1", len(unique))
	}
}

func TestApprovalBindsPlanHashAndExpiry(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	store, executions := newTestStore(t, now)

	c, err := store.Submit(context.Background(), "delete_file", map[string]any{"path": "/tmp/a.txt"})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	if _, err := store.Approve(context.Background(), c.ID, "deadbeef"); !errors.Is(err, confirm.ErrHashMismatch) {
		t.Fatalf("wrong-hash approve: err = %v, want ErrHashMismatch", err)
	}

	approved, err := store.Approve(context.Background(), c.ID, c.Plan.Hash)
	if err != nil {
		t.Fatalf("Approve: %v", err)
	}
	if approved.Status != confirm.StatusApproved || approved.ConfirmedAt == nil {
		t.Fatalf("unexpected approved record: %+v", approved)
	}

	executed, err := store.Execute(context.Background(), c.ID)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if executed.Status != confirm.StatusExecuted || executed.Result == nil {
		t.Fatalf("unexpected executed record: %+v", executed)
	}
	if executions.Load() != 1 {
		t.Fatalf("executor ran %d times, want 1", executions.Load())
	}

	// Re-execution must return the stored result and not rerun the side effect.
	again, err := store.Execute(context.Background(), c.ID)
	if err != nil {
		t.Fatalf("second Execute: %v", err)
	}
	if again.ID != c.ID || executions.Load() != 1 {
		t.Fatalf("side effect repeated: count=%d", executions.Load())
	}
}

func TestChangedParamsForceNewApproval(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	store, _ := newTestStore(t, now)

	first, err := store.Submit(context.Background(), "delete_file", map[string]any{"path": "/tmp/a.txt"})
	if err != nil {
		t.Fatalf("Submit first: %v", err)
	}
	second, err := store.Submit(context.Background(), "delete_file", map[string]any{"path": "/tmp/b.txt"})
	if err != nil {
		t.Fatalf("Submit second: %v", err)
	}
	if first.ID == second.ID || first.Plan.Hash == second.Plan.Hash {
		t.Fatal("changed params must produce a new plan hash and confirmation")
	}

	// The old approval cannot be reused with the new hash.
	if _, err := store.Approve(context.Background(), first.ID, second.Plan.Hash); !errors.Is(err, confirm.ErrHashMismatch) {
		t.Fatalf("cross-version approval: err = %v, want ErrHashMismatch", err)
	}
}

func TestExpiredConfirmationCannotBeApproved(t *testing.T) {
	current := time.Unix(1_700_000_000, 0).UTC()
	store, _ := newTestStore(t, current)

	c, err := store.Submit(context.Background(), "write_file", map[string]any{"path": "/tmp/x"})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	store.WithClock(func() time.Time { return current.Add(2 * time.Minute) })
	if _, err := store.Approve(context.Background(), c.ID, c.Plan.Hash); !errors.Is(err, confirm.ErrExpired) {
		t.Fatalf("late approve: err = %v, want ErrExpired", err)
	}
	got, err := store.Get(c.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != confirm.StatusExpired {
		t.Fatalf("status = %s, want expired", got.Status)
	}

	// A resubmission after expiry creates a fresh confirmation to re-approve.
	fresh, err := store.Submit(context.Background(), "write_file", map[string]any{"path": "/tmp/x"})
	if err != nil {
		t.Fatalf("resubmit: %v", err)
	}
	if fresh.ID == c.ID {
		t.Fatal("expired submission must not be reused")
	}
}

func TestRejectAndRepeatedDecisions(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	store, _ := newTestStore(t, now)

	c, err := store.Submit(context.Background(), "send_message", map[string]any{"channel": "ops"})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	rejected, err := store.Reject(context.Background(), c.ID, c.Plan.Hash)
	if err != nil {
		t.Fatalf("Reject: %v", err)
	}
	if rejected.Status != confirm.StatusRejected {
		t.Fatalf("status = %s, want rejected", rejected.Status)
	}
	if _, err := store.Approve(context.Background(), c.ID, c.Plan.Hash); !errors.Is(err, confirm.ErrNotPending) {
		t.Fatalf("approve after reject: err = %v, want ErrNotPending", err)
	}
}

func TestArchiveReceivesPlanHashAndResult(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "archive.json")
	archiver, err := archive.Open(path)
	if err != nil {
		t.Fatalf("archive.Open: %v", err)
	}

	now := time.Unix(1_700_000_000, 0).UTC()
	var executions atomic.Int64
	store := confirm.NewStore(archiver, func(plan.Plan) map[string]any {
		executions.Add(1)
		return map[string]any{"status": "simulated-ok"}
	}).WithClock(func() time.Time { return now }).WithTTL(time.Minute)

	c, err := store.Submit(context.Background(), "delete_file", map[string]any{"path": "/tmp/a.txt"})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if _, err := store.Approve(context.Background(), c.ID, c.Plan.Hash); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	if _, err := store.Execute(context.Background(), c.ID); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	records, err := archiver.Read()
	if err != nil {
		t.Fatalf("archive.Read: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("got %d records, want 3 (plan/approved/result)", len(records))
	}
	wantKinds := []archive.Kind{archive.KindPlan, archive.KindApproved, archive.KindResult}
	for i, want := range wantKinds {
		if records[i].Kind != want {
			t.Fatalf("record %d kind = %s, want %s", i, records[i].Kind, want)
		}
		if records[i].PlanHash != c.Plan.Hash {
			t.Fatalf("record %d hash mismatch", i)
		}
	}
	if records[2].Result["status"] != "simulated-ok" {
		t.Fatalf("execution result not archived: %+v", records[2].Result)
	}
}
