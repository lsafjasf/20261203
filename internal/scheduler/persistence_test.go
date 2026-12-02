package scheduler

import (
	"path/filepath"
	"testing"
	"time"

	"capacityq/internal/budget"
	"capacityq/internal/model"
	"capacityq/internal/store"
)

func newStartedScheduler(t *testing.T, dir string, capacity int) *Scheduler {
	t.Helper()
	plans := map[string]model.Plan{"basic": {Name: "basic", MaxConcurrent: 1}}
	tenants := []model.Tenant{{ID: "a", Plan: "basic", Active: true}}
	bm := budget.NewManager(capacity, plans, tenants)
	st, err := store.New(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.TickInterval = 15 * time.Millisecond
	cfg.SaveInterval = 30 * time.Millisecond
	cfg.StarvationAfter = 200 * time.Millisecond
	sch := New(cfg, bm, st)
	if err := sch.Start(); err != nil {
		t.Fatal(err)
	}
	return sch
}

func TestQueuedJobsAndStarvationPersistAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	sch := newStartedScheduler(t, dir, 1)

	running, err := sch.Submit(SubmitRequest{TenantID: "a", DurationMS: 5000})
	if err != nil {
		t.Fatal(err)
	}
	queued, err := sch.Submit(SubmitRequest{TenantID: "a", DurationMS: 500})
	if err != nil {
		t.Fatal(err)
	}
	if queued.Status != model.StatusQueued {
		t.Fatalf("expected queued, got %s", queued.Status)
	}

	waitFor(t, func() bool {
		for _, ev := range sch.Starvations(false) {
			if ev.JobID == queued.ID {
				return true
			}
		}
		return false
	}, 2*time.Second, "starvation persisted-ready")

	if err := sch.Stop(); err != nil {
		t.Fatal(err)
	}

	restarted := newStartedScheduler(t, dir, 1)
	t.Cleanup(func() { _ = restarted.Stop() })

	waitFor(t, func() bool { return restarted.QueueLength() >= 1 }, time.Second, "reloaded queue")
	ids := map[string]bool{}
	for _, j := range restarted.QueueViews() {
		ids[j.ID] = true
	}
	if !ids[queued.ID] {
		t.Fatal("queued job was not restored from JSON")
	}
	if !ids[running.ID] {
		t.Fatal("interrupted running job must be re-queued, not silently dropped")
	}
	if len(restarted.Starvations(false)) == 0 {
		t.Fatal("starvation history was not restored from JSON")
	}
}
