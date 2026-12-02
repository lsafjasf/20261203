package scheduler

import (
	"time"

	"capacityq/internal/model"
	"capacityq/internal/store"
)

func (s *Scheduler) saveLocked() error {
	jobs := make([]model.Job, 0, len(s.waiting)+len(s.running)+len(s.history))
	for _, j := range s.waiting {
		jobs = append(jobs, *j)
	}
	for _, j := range s.running {
		jobs = append(jobs, *j)
	}
	for _, j := range s.history {
		jobs = append(jobs, *j)
	}

	usage := make(map[string]model.TenantUsage, len(s.usage))
	for id, u := range s.usage {
		usage[id] = *u
	}

	snap := store.Snapshot{
		SavedAt:     s.now().Format(time.RFC3339Nano),
		Jobs:        jobs,
		Starvations: s.starvings,
		Usage:       usage,
	}
	return s.store.Save(snap)
}

func (s *Scheduler) load() error {
	snap, err := s.store.Load()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	s.starvings = snap.Starvations
	if s.starvings == nil {
		s.starvings = []model.StarvationEvent{}
	}
	for _, ev := range s.starvings {
		if !ev.Resolved {
			s.starved[ev.JobID] = ev.ID
		}
	}
	for id, u := range snap.Usage {
		copy := u
		copy.Queued = 0
		copy.Running = 0
		s.usage[id] = &copy
	}

	for i := range snap.Jobs {
		j := snap.Jobs[i]
		j.CancelCh = make(chan struct{})
		switch j.Status {
		case model.StatusQueued:
			if _, ok := s.budgets.Tenant(j.TenantID); !ok {
				continue
			}
			job := j
			s.waiting = append(s.waiting, &job)
			s.all[job.ID] = &job
			s.ensureUsageLocked(job.TenantID).Queued++
		case model.StatusRunning:
			// Semaphores start empty at boot, so interrupted in-flight
			// work cannot keep a token. Re-queue it for fairness.
			j.Status = model.StatusQueued
			j.StartedAt = time.Time{}
			if _, ok := s.budgets.Tenant(j.TenantID); ok {
				job := j
				s.waiting = append(s.waiting, &job)
				s.all[job.ID] = &job
				s.ensureUsageLocked(job.TenantID).Queued++
			}
		default:
			if _, ok := s.all[j.ID]; !ok {
				job := j
				s.all[job.ID] = &job
				s.history = append(s.history, &job)
			}
		}
	}
	return nil
}

func (s *Scheduler) QueueLength() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.waiting)
}

func (s *Scheduler) RunningLength() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.running)
}
