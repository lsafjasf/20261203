package main

import "time"

type Severity string

const (
	SeveritySEV1 Severity = "SEV1"
	SeveritySEV2 Severity = "SEV2"
	SeveritySEV3 Severity = "SEV3"
)

type Phase string

const (
	PhaseDetected   Phase = "detected"
	PhaseTriage     Phase = "triage"
	PhaseMitigation Phase = "mitigation"
	PhaseRecovery   Phase = "recovery"
	PhaseResolved   Phase = "resolved"
)

type TaskStatus string

const (
	TaskStatusPending   TaskStatus = "pending"
	TaskStatusCompleted TaskStatus = "completed"
)

type StepStatus string

const (
	StepStatusPending   StepStatus = "pending"
	StepStatusSucceeded StepStatus = "succeeded"
	StepStatusFailed    StepStatus = "failed"
)

type WorkflowStatus string

const (
	WorkflowStatusNotStarted WorkflowStatus = "not_started"
	WorkflowStatusRunning    WorkflowStatus = "running"
	WorkflowStatusPartial    WorkflowStatus = "partial_failure"
	WorkflowStatusCompleted  WorkflowStatus = "completed"
)

type Task struct {
	ID             string     `json:"id"`
	Key            string     `json:"key"`
	Title          string     `json:"title"`
	Phase          Phase      `json:"phase"`
	Owner          string     `json:"owner"`
	Evidence       string     `json:"evidence"`
	Status         TaskStatus `json:"status"`
	Version        int        `json:"version"`
	Active         bool       `json:"active"`
	Irreversible   bool       `json:"irreversible"`
	ManualNote     string     `json:"manualNote,omitempty"`
	NoteLocked     bool       `json:"noteLocked,omitempty"`
	CompletedAt    *time.Time `json:"completedAt,omitempty"`
	EvidenceLocked bool       `json:"evidenceLocked,omitempty"`
}

type ExternalReceipt struct {
	ID             string    `json:"id"`
	IdempotencyKey string    `json:"idempotencyKey"`
	Kind           string    `json:"kind"`
	Reference      string    `json:"reference"`
	Message        string    `json:"message,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
}

type WorkflowStep struct {
	Key            string           `json:"key"`
	Name           string           `json:"name"`
	Status         StepStatus       `json:"status"`
	IdempotencyKey string           `json:"idempotencyKey"`
	Attempts       int              `json:"attempts"`
	LastError      string           `json:"lastError,omitempty"`
	Receipt        *ExternalReceipt `json:"receipt,omitempty"`
	UpdatedAt      time.Time        `json:"updatedAt"`
}

type Workflow struct {
	Status     WorkflowStatus `json:"status"`
	Steps      []WorkflowStep `json:"steps"`
	LastRunAt  *time.Time     `json:"lastRunAt,omitempty"`
	LastAction string         `json:"lastAction,omitempty"`
}

type Incident struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Severity  Severity  `json:"severity"`
	Phase     Phase     `json:"phase"`
	Revision  int       `json:"revision"`
	Tasks     []Task    `json:"tasks"`
	Workflow  Workflow  `json:"workflow"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type State struct {
	Incidents       []*Incident       `json:"incidents"`
	ExternalActions []ExternalReceipt `json:"externalActions"`
}

type TaskTemplate struct {
	Key          string
	Title        string
	Phase        Phase
	DefaultOwner string
	Irreversible bool
}

type NotificationTemplate struct {
	ID       string   `json:"id"`
	Severity Severity `json:"severity"`
	Channel  string   `json:"channel"`
	Subject  string   `json:"subject"`
	Body     string   `json:"body"`
}

type Suggestion struct {
	ID       string   `json:"id"`
	Severity Severity `json:"severity"`
	Phase    Phase    `json:"phase"`
	Title    string   `json:"title"`
	Detail   string   `json:"detail"`
	Priority int      `json:"priority"`
}
