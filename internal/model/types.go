package model

import "time"

type JobStatus string

const (
	StatusQueued    JobStatus = "queued"
	StatusRunning   JobStatus = "running"
	StatusCompleted JobStatus = "completed"
	StatusCanceled  JobStatus = "canceled"
	StatusRejected  JobStatus = "rejected"
)

type Priority string

const (
	PriorityLow      Priority = "low"
	PriorityNormal   Priority = "normal"
	PriorityHigh     Priority = "high"
	PriorityCritical Priority = "critical"
)

func (p Priority) Base() int {
	switch p {
	case PriorityCritical:
		return 40
	case PriorityHigh:
		return 30
	case PriorityNormal:
		return 20
	case PriorityLow:
		return 10
	default:
		return 20
	}
}

type Plan struct {
	Name          string `json:"name"`
	MaxConcurrent int    `json:"maxConcurrent"`
	Weight        int    `json:"weight"`
}

type Tenant struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Plan   string `json:"plan"`
	Active bool   `json:"active"`
}

type Job struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenantId"`
	Priority    Priority  `json:"priority"`
	Status      JobStatus `json:"status"`
	DurationMS  int64     `json:"durationMs"`
	SubmittedAt time.Time `json:"submittedAt"`
	StartedAt   time.Time `json:"startedAt,omitempty"`
	FinishedAt  time.Time `json:"finishedAt,omitempty"`
	Canceled    bool      `json:"canceled"`
	Reason      string    `json:"reason,omitempty"`
	Mock        bool      `json:"mock"`

	CancelCh chan struct{} `json:"-"`
}

type JobView struct {
	Job
	Position        int   `json:"position,omitempty"`
	WaitMS          int64 `json:"waitMs,omitempty"`
	EstimatedWaitMS int64 `json:"estimatedWaitMs,omitempty"`
	ElapsedMS       int64 `json:"elapsedMs,omitempty"`
	ProgressPct     int   `json:"progressPct,omitempty"`
	AgingScore      int   `json:"agingScore,omitempty"`
}

type StarvationEvent struct {
	ID          string    `json:"id"`
	JobID       string    `json:"jobId"`
	TenantID    string    `json:"tenantId"`
	Priority    Priority  `json:"priority"`
	TriggeredAt time.Time `json:"triggeredAt"`
	WaitMS      int64     `json:"waitMs"`
	ResolvedAt  time.Time `json:"resolvedAt,omitempty"`
	Resolved    bool      `json:"resolved"`
}

type TenantUsage struct {
	TenantID   string `json:"tenantId"`
	Plan       string `json:"plan"`
	Running    int    `json:"running"`
	Queued     int    `json:"queued"`
	Capacity   int    `json:"capacity"`
	Completed  int64  `json:"completed"`
	Canceled   int64  `json:"canceled"`
	Rejected   int64  `json:"rejected"`
	ConsumedMS int64  `json:"consumedMs"`
}

type CapacitySnapshot struct {
	At              time.Time     `json:"at"`
	GlobalCapacity  int           `json:"globalCapacity"`
	GlobalInUse     int           `json:"globalInUse"`
	GlobalAvailable int           `json:"globalAvailable"`
	Queued          int           `json:"queued"`
	Running         int           `json:"running"`
	Completed       int64         `json:"completed"`
	Canceled        int64         `json:"canceled"`
	Rejected        int64         `json:"rejected"`
	Tenants         []TenantUsage `json:"tenants"`
	MockRunning     bool          `json:"mockRunning"`
}
