package scheduler

import (
	"time"

	"capacityq/internal/model"
)

func (s *Scheduler) tick() {
	s.mu.Lock()
	now := s.now()
	s.detectStarvationLocked(now)

	if len(s.waiting) == 0 {
		s.mu.Unlock()
		return
	}
	ranked := RankWaiting(s.waiting, now, s.cfg.AgingPerSecond)
	remaining := make([]*model.Job, 0, len(ranked))
	admitted := make([]*model.Job, 0)

	for _, job := range ranked {
		if job.Canceled {
			continue
		}
		ok, err := s.budgets.TryAcquireOK(job.TenantID)
		if err != nil {
			remaining = append(remaining, job)
			continue
		}
		if !ok {
			// Global or tenant plan budget is full. Earlier jobs
			// consume the available slots, so keep the rest queued.
			remaining = append(remaining, job)
			continue
		}
		job.Status = model.StatusRunning
		job.StartedAt = now
		s.running[job.ID] = job
		if u, ok := s.usage[job.TenantID]; ok && u.Queued > 0 {
			u.Queued--
		}
		admitted = append(admitted, job)
		s.resolveStarvationLocked(job.ID, now)
	}
	s.waiting = remaining
	s.mu.Unlock()

	for _, job := range admitted {
		go s.runJob(job)
	}
	s.dirty.Store(true)
}

func (s *Scheduler) runJob(job *model.Job) {
	dur := time.Duration(job.DurationMS) * time.Millisecond
	timer := time.NewTimer(dur)
	defer timer.Stop()
	select {
	case <-timer.C:
		s.finish(job, model.StatusCompleted, "")
	case <-job.CancelCh:
		s.finish(job, model.StatusCanceled, "canceled while running")
	case <-s.stopCh:
		return
	}
}

func (s *Scheduler) finish(job *model.Job, status model.JobStatus, reason string) {
	s.budgets.Release(job.TenantID)

	s.mu.Lock()
	now := s.now()
	job.Status = status
	job.FinishedAt = now
	if reason != "" {
		job.Reason = reason
	}
	delete(s.running, job.ID)
	elapsed := job.FinishedAt.Sub(job.StartedAt).Milliseconds()
	s.resolveStarvationLocked(job.ID, now)

	u := s.ensureUsageLocked(job.TenantID)
	switch status {
	case model.StatusCompleted:
		u.Completed++
		u.ConsumedMS += elapsed
	case model.StatusCanceled:
		u.Canceled++
	case model.StatusRejected:
		u.Rejected++
	}
	s.pushHistoryLocked(job)
	s.mu.Unlock()

	s.dirty.Store(true)
	s.signal()
}

func (s *Scheduler) detectStarvationLocked(now time.Time) {
	for _, job := range s.waiting {
		waited := now.Sub(job.SubmittedAt)
		if waited < s.cfg.StarvationAfter {
			continue
		}
		if _, open := s.starved[job.ID]; open {
			continue
		}
		ev := model.StarvationEvent{
			ID:          s.newID("starve"),
			JobID:       job.ID,
			TenantID:    job.TenantID,
			Priority:    job.Priority,
			TriggeredAt: now,
			WaitMS:      waited.Milliseconds(),
		}
		s.starvings = append(s.starvings, ev)
		s.starved[job.ID] = ev.ID
		s.trimStarvationLocked()
	}
}

func (s *Scheduler) resolveStarvationLocked(jobID string, now time.Time) {
	evID, ok := s.starved[jobID]
	if !ok {
		return
	}
	delete(s.starved, jobID)
	for i := range s.starvings {
		if s.starvings[i].ID == evID && !s.starvings[i].Resolved {
			s.starvings[i].Resolved = true
			s.starvings[i].ResolvedAt = now
			return
		}
	}
}

func (s *Scheduler) trimStarvationLocked() {
	const maxEvents = 200
	if len(s.starvings) <= maxEvents {
		return
	}
	s.starvings = append([]model.StarvationEvent(nil), s.starvings[len(s.starvings)-maxEvents:]...)
}

func (s *Scheduler) pushHistoryLocked(job *model.Job) {
	s.history = append(s.history, job)
	if len(s.history) > s.cfg.MaxHistory {
		s.history = s.history[len(s.history)-s.cfg.MaxHistory:]
	}
}
