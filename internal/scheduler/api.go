package scheduler

import (
	"strings"
	"time"

	"capacityq/internal/budget"
	"capacityq/internal/model"
)

type SubmitRequest struct {
	TenantID   string         `json:"tenantId"`
	Priority   model.Priority `json:"priority"`
	DurationMS int64          `json:"durationMs"`
	Mock       bool           `json:"mock"`
}

func (s *Scheduler) Submit(req SubmitRequest) (*model.JobView, error) {
	if _, ok := s.budgets.Tenant(req.TenantID); !ok {
		return nil, budget.ErrUnknownTenant
	}
	priority := req.Priority
	if priority == "" {
		priority = model.PriorityNormal
	}
	durationMS := req.DurationMS
	if durationMS <= 0 {
		durationMS = s.cfg.DefaultDuration.Milliseconds()
	}

	s.mu.Lock()
	queuedForTenant := 0
	for _, j := range s.waiting {
		if j.TenantID == req.TenantID {
			queuedForTenant++
		}
	}
	if queuedForTenant >= s.cfg.MaxQueuePerTenant {
		s.mu.Unlock()
		return nil, ErrQueueFull
	}

	job := &model.Job{
		ID:          s.newID("job"),
		TenantID:    req.TenantID,
		Priority:    priority,
		Status:      model.StatusQueued,
		DurationMS:  durationMS,
		SubmittedAt: s.now(),
		Mock:        req.Mock,
		CancelCh:    make(chan struct{}),
	}
	s.waiting = append(s.waiting, job)
	s.all[job.ID] = job
	u := s.ensureUsageLocked(job.TenantID)
	u.Queued++
	s.mu.Unlock()

	s.dirty.Store(true)
	s.signal()

	// Give the admission loop a chance to run immediately so callers
	// either see "running" or an accurate queue position.
	time.Sleep(5 * time.Millisecond)
	return s.JobView(job.ID)
}

func (s *Scheduler) Cancel(jobID string) (*model.JobView, error) {
	s.mu.Lock()
	job, ok := s.all[jobID]
	if !ok {
		s.mu.Unlock()
		return nil, ErrNotFound
	}
	switch job.Status {
	case model.StatusCompleted, model.StatusCanceled, model.StatusRejected:
		s.mu.Unlock()
		return nil, ErrBadState
	case model.StatusQueued:
		job.Canceled = true
		job.Status = model.StatusCanceled
		job.FinishedAt = s.now()
		job.Reason = "canceled while queued"
		close(job.CancelCh)
		s.removeWaitingLocked(jobID)
		u := s.ensureUsageLocked(job.TenantID)
		u.Queued--
		u.Canceled++
		s.resolveStarvationLocked(jobID, s.now())
		s.pushHistoryLocked(job)
		s.mu.Unlock()
		s.dirty.Store(true)
		return s.JobView(jobID)
	case model.StatusRunning:
		close(job.CancelCh)
		s.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
		return s.JobView(jobID)
	}
	s.mu.Unlock()
	return nil, ErrBadState
}

func (s *Scheduler) removeWaitingLocked(jobID string) {
	out := s.waiting[:0]
	for _, j := range s.waiting {
		if j.ID != jobID {
			out = append(out, j)
		}
	}
	s.waiting = out
}

func (s *Scheduler) ensureUsageLocked(tenantID string) *model.TenantUsage {
	u, ok := s.usage[tenantID]
	if !ok {
		u = &model.TenantUsage{TenantID: tenantID}
		if t, ok := s.budgets.Tenant(tenantID); ok {
			u.Plan = t.Plan
		}
		s.usage[tenantID] = u
	}
	return u
}

func (s *Scheduler) Search(query string, status model.JobStatus, limit int) []model.JobView {
	q := strings.ToLower(strings.TrimSpace(query))
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()

	out := make([]model.JobView, 0)
	positions := s.positionsLocked(now)
	etas := s.etaLocked(now, positions)

	collect := func(job *model.Job) {
		if status != "" && job.Status != status {
			return
		}
		if q != "" && !strings.Contains(strings.ToLower(job.ID), q) &&
			!strings.Contains(strings.ToLower(job.TenantID), q) {
			return
		}
		out = append(out, s.viewLocked(job, now, positions, etas))
	}
	for _, j := range s.waiting {
		collect(j)
	}
	for _, j := range s.running {
		collect(j)
	}
	for i := len(s.history) - 1; i >= 0; i-- {
		collect(s.history[i])
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
