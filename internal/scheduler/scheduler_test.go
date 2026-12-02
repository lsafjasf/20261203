package scheduler

import (
	"path/filepath"
	"testing"
	"time"

	"capacityq/internal/budget"
	"capacityq/internal/model"
	"capacityq/internal/store"
)

func testScheduler(t *testing.T, capacity int) (*Scheduler, *budget.Manager) {
	t.Helper()
	plans := map[string]model.Plan{
		"basic":   {Name: "basic", MaxConcurrent: 2},
		"premium": {Name: "premium", MaxConcurrent: 4},
	}
	tenants := []model.Tenant{
		{ID: "a", Plan: "basic", Active: true},
		{ID: "b", Plan: "premium", Active: true},
	}
	bm := budget.NewManager(capacity, plans, tenants)
	st, err := store.New(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.TickInterval = 20 * time.Millisecond
	cfg.SaveInterval = 50 * time.Millisecond
	cfg.StarvationAfter = 250 * time.Millisecond
	cfg.DefaultDuration = 300 * time.Millisecond
	sch := New(cfg, bm, st)
	if err := sch.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sch.Stop() })
	return sch, bm
}

func waitFor(t *testing.T, condition func() bool, timeout time.Duration, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for: " + msg)
}

func TestSubmitRunsAndCompletes(t *testing.T) {
	sch, _ := testScheduler(t, 2)
	view, err := sch.Submit(SubmitRequest{TenantID: "a", DurationMS: 60})
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != model.StatusRunning {
		t.Fatalf("expected immediate running with free budget, got %s", view.Status)
	}
	waitFor(t, func() bool {
		v, _ := sch.JobView(view.ID)
		return v.Status == model.StatusCompleted
	}, time.Second, "job completion")
}

func TestHardBudgetQueuesExcessRequests(t *testing.T) {
	sch, _ := testScheduler(t, 2)
	long := int64(800)
	first, _ := sch.Submit(SubmitRequest{TenantID: "a", DurationMS: long})
	second, _ := sch.Submit(SubmitRequest{TenantID: "a", DurationMS: long})
	third, _ := sch.Submit(SubmitRequest{TenantID: "b", Priority: model.PriorityCritical, DurationMS: long})

	if first.Status != model.StatusRunning || second.Status != model.StatusRunning {
		t.Fatalf("first two should run: %s %s", first.Status, second.Status)
	}
	if third.Status != model.StatusQueued || third.Position != 1 {
		t.Fatalf("critical job still cannot exceed total budget: status=%s pos=%d", third.Status, third.Position)
	}
	if third.EstimatedWaitMS <= 0 {
		t.Fatal("rate-limited request must expose an estimated wait")
	}
}

func TestTenantQueuedCounterDecrementsOnAdmissionAndCancel(t *testing.T) {
	sch, _ := testScheduler(t, 1)
	_, _ = sch.Submit(SubmitRequest{TenantID: "a", DurationMS: 2000})
	queued, _ := sch.Submit(SubmitRequest{TenantID: "a", DurationMS: 2000})

	waitFor(t, func() bool {
		return sch.Snapshot(false).Queued == 1
	}, time.Second, "queued count of 1")

	if _, err := sch.Cancel(queued.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		return sch.Snapshot(false).Queued == 0
	}, time.Second, "queued count back to zero after cancel")
}

func TestAgingPreventsIndefiniteStarvation(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	low := &model.Job{ID: "low", Priority: model.PriorityLow, SubmittedAt: now}
	freshHigh := &model.Job{ID: "high", Priority: model.PriorityCritical, SubmittedAt: now.Add(30 * time.Second)}

	ranked := RankWaiting([]*model.Job{freshHigh, low}, now.Add(30*time.Second), 2)
	if ranked[0].ID != "low" {
		t.Fatalf("aged low-priority job should overtake fresh critical job, got %s first", ranked[0].ID)
	}

	scoreAtStart := AgingScore(low, now, 2)
	scoreLater := AgingScore(low, now.Add(time.Minute), 2)
	if scoreLater <= scoreAtStart {
		t.Fatal("aging score must increase over wait time")
	}
}

func TestCancelQueuedAndRunningJobs(t *testing.T) {
	sch, _ := testScheduler(t, 1)
	running, _ := sch.Submit(SubmitRequest{TenantID: "a", DurationMS: 1000})
	queued, _ := sch.Submit(SubmitRequest{TenantID: "b", DurationMS: 1000})

	if queued.Status != model.StatusQueued {
		t.Fatalf("second job should queue, got %s", queued.Status)
	}
	canceledQueued, err := sch.Cancel(queued.ID)
	if err != nil || canceledQueued.Status != model.StatusCanceled {
		t.Fatalf("cancel queued: %v status=%s", err, canceledQueued.Status)
	}

	_, err = sch.Cancel(running.ID)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		v, _ := sch.JobView(running.ID)
		return v.Status == model.StatusCanceled
	}, time.Second, "running job cancellation")
}

func TestStarvationDetectionAndResolution(t *testing.T) {
	sch, _ := testScheduler(t, 1)
	running, _ := sch.Submit(SubmitRequest{TenantID: "a", DurationMS: 1500})
	queued, _ := sch.Submit(SubmitRequest{TenantID: "b", DurationMS: 200})

	waitFor(t, func() bool {
		for _, ev := range sch.Starvations(false) {
			if ev.JobID == queued.ID && !ev.Resolved {
				return true
			}
		}
		return false
	}, 2*time.Second, "starvation event")

	_, _ = sch.Cancel(running.ID)
	waitFor(t, func() bool {
		for _, ev := range sch.Starvations(false) {
			if ev.JobID == queued.ID && ev.Resolved {
				return true
			}
		}
		return false
	}, 2*time.Second, "starvation resolution after admission")
}

func TestSearchFiltersByTenantAndStatus(t *testing.T) {
	sch, _ := testScheduler(t, 4)
	_, _ = sch.Submit(SubmitRequest{TenantID: "a", DurationMS: 3000})
	_, _ = sch.Submit(SubmitRequest{TenantID: "b", DurationMS: 3000})
	waitFor(t, func() bool { return sch.RunningLength() == 2 }, time.Second, "jobs start")

	results := sch.Search("a", "", 0)
	if len(results) != 1 || results[0].TenantID != "a" {
		t.Fatalf("tenant search returned %+v", results)
	}
	running := sch.Search("", model.StatusRunning, 0)
	if len(running) != 2 {
		t.Fatalf("expected 2 running jobs, got %d", len(running))
	}
}
