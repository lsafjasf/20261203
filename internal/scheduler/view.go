package scheduler

import (
	"time"

	"capacityq/internal/model"
)

// positionsLocked maps each waiting job id to its 1-based position in the
// effective admission order (priority + aging), persisted into the JSON
// snapshot for the status page.
func (s *Scheduler) positionsLocked(now time.Time) map[string]int {
	ranked := RankWaiting(s.waiting, now, s.cfg.AgingPerSecond)
	pos := make(map[string]int, len(ranked))
	for i, j := range ranked {
		pos[j.ID] = i + 1
	}
	return pos
}

// etaLocked estimates the wait from the total remaining work ahead of a
// job divided by the global parallel capacity. It is a bounded estimate
// shown to rate-limited callers, not a scheduling guarantee.
func (s *Scheduler) etaLocked(now time.Time, positions map[string]int) map[string]int64 {
	globalCap, _, _ := s.budgets.Global()
	if globalCap < 1 {
		globalCap = 1
	}
	ranked := RankWaiting(s.waiting, now, s.cfg.AgingPerSecond)

	var workloadAhead int64
	for _, rj := range s.running {
		elapsed := now.Sub(rj.StartedAt).Milliseconds()
		remaining := rj.DurationMS - elapsed
		if remaining < 0 {
			remaining = 0
		}
		workloadAhead += remaining
	}

	etas := make(map[string]int64, len(ranked))
	for _, j := range ranked {
		eta := (workloadAhead + int64(positions[j.ID]-1)*j.DurationMS) / int64(globalCap)
		if eta < 0 {
			eta = 0
		}
		if eta > 3600_000 {
			eta = 3600_000
		}
		etas[j.ID] = eta
		workloadAhead += j.DurationMS
	}
	return etas
}

func (s *Scheduler) viewLocked(job *model.Job, now time.Time, positions map[string]int, etas map[string]int64) model.JobView {
	v := model.JobView{Job: *job}
	v.AgingScore = AgingScore(job, now, s.cfg.AgingPerSecond)
	switch job.Status {
	case model.StatusQueued:
		if pos, ok := positions[job.ID]; ok {
			v.Position = pos
		}
		if eta, ok := etas[job.ID]; ok {
			v.EstimatedWaitMS = eta
		}
		v.WaitMS = now.Sub(job.SubmittedAt).Milliseconds()
	case model.StatusRunning:
		elapsed := now.Sub(job.StartedAt).Milliseconds()
		v.ElapsedMS = elapsed
		if job.DurationMS > 0 {
			pct := int(elapsed * 100 / job.DurationMS)
			if pct > 100 {
				pct = 100
			}
			if pct < 0 {
				pct = 0
			}
			v.ProgressPct = pct
		}
	}
	return v
}

func (s *Scheduler) JobView(jobID string) (*model.JobView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.all[jobID]
	if !ok {
		return nil, ErrNotFound
	}
	now := s.now()
	positions := s.positionsLocked(now)
	etas := s.etaLocked(now, positions)
	v := s.viewLocked(job, now, positions, etas)
	return &v, nil
}

func (s *Scheduler) QueueViews() []model.JobView {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	positions := s.positionsLocked(now)
	etas := s.etaLocked(now, positions)
	out := make([]model.JobView, 0, len(s.waiting))
	for _, j := range s.waiting {
		out = append(out, s.viewLocked(j, now, positions, etas))
	}
	return out
}

func (s *Scheduler) Starvations(openOnly bool) []model.StarvationEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.StarvationEvent, 0, len(s.starvings))
	for i := len(s.starvings) - 1; i >= 0; i-- {
		ev := s.starvings[i]
		if openOnly && ev.Resolved {
			continue
		}
		out = append(out, ev)
	}
	return out
}

func (s *Scheduler) Snapshot(mockRunning bool) model.CapacitySnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	cap, inUse, available := s.budgets.Global()
	snap := model.CapacitySnapshot{
		At:              s.now(),
		GlobalCapacity:  cap,
		GlobalInUse:     inUse,
		GlobalAvailable: available,
		Queued:          len(s.waiting),
		Running:         len(s.running),
		MockRunning:     mockRunning,
		Tenants:         make([]model.TenantUsage, 0, len(s.usage)),
	}
	for _, u := range s.usage {
		copy := *u
		copy.Queued = 0
		copy.Running = 0
		for _, j := range s.waiting {
			if j.TenantID == u.TenantID {
				copy.Queued++
			}
		}
		for _, j := range s.running {
			if j.TenantID == u.TenantID {
				copy.Running++
			}
		}
		if tc, _, _, ok := s.budgets.TenantBudget(u.TenantID); ok {
			copy.Capacity = tc
		}
		snap.Tenants = append(snap.Tenants, copy)
		snap.Completed += copy.Completed
		snap.Canceled += copy.Canceled
		snap.Rejected += copy.Rejected
	}
	return snap
}
