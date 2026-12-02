package main

import "time"

const (
	StatusDraft          = "draft"
	StatusSubmitting     = "submitting"
	StatusFailed         = "failed"
	StatusPending        = "pending_approval"
	StatusApproved       = "approved"
	StatusRejected       = "rejected"
	StatusNeedsAttention = "needs_attention"
)

type FieldState struct {
	Value       any        `json:"value"`
	Confirmed   bool       `json:"confirmed"`
	Revision    int64      `json:"revision"`
	UpdatedAt   *time.Time `json:"updatedAt,omitempty"`
	UpdatedBy   string     `json:"updatedBy,omitempty"`
	ConfirmedAt *time.Time `json:"confirmedAt,omitempty"`
	ConfirmedBy string     `json:"confirmedBy,omitempty"`
}

type Draft struct {
	ID            string                 `json:"id"`
	Applicant     string                 `json:"applicant"`
	CreatedAt     time.Time              `json:"createdAt"`
	UpdatedAt     time.Time              `json:"updatedAt"`
	Revision      int64                  `json:"revision"`
	SchemaVersion int                    `json:"schemaVersion"`
	Fields        map[string]*FieldState `json:"fields"`
	Approval      ApprovalState          `json:"approval"`
}

type SourceFile struct {
	DraftID  string          `json:"draftId"`
	Versions []SourceVersion `json:"versions"`
}

type SourceVersion struct {
	Version   int            `json:"version"`
	Kind      string         `json:"kind"`
	Actor     string         `json:"actor"`
	CreatedAt time.Time      `json:"createdAt"`
	Values    map[string]any `json:"values"`
	Changes   map[string]any `json:"changes"`
}

type Snapshot struct {
	DraftID       string                 `json:"draftId"`
	Version       int64                  `json:"version"`
	CreatedAt     time.Time              `json:"createdAt"`
	Actor         string                 `json:"actor"`
	Reason        string                 `json:"reason"`
	ChangedFields []string               `json:"changedFields"`
	Fields        map[string]*FieldState `json:"fields"`
	Approval      ApprovalState          `json:"approval"`
}

type ApprovalState struct {
	Status         string              `json:"status"`
	ApprovalID     string              `json:"approvalId,omitempty"`
	IdempotencyKey string              `json:"idempotencyKey,omitempty"`
	Failure        string              `json:"failure,omitempty"`
	SubmittedAt    *time.Time          `json:"submittedAt,omitempty"`
	CreatedAt      *time.Time          `json:"createdAt,omitempty"`
	DecidedAt      *time.Time          `json:"decidedAt,omitempty"`
	DecisionNote   string              `json:"decisionNote,omitempty"`
	Attempts       []SubmissionAttempt `json:"attempts"`
}

type SubmissionAttempt struct {
	At             time.Time `json:"at"`
	Actor          string    `json:"actor"`
	IdempotencyKey string    `json:"idempotencyKey"`
	Outcome        string    `json:"outcome"`
	Message        string    `json:"message,omitempty"`
}

type ApprovalRecord struct {
	ApprovalID   string    `json:"approvalId"`
	DraftID      string    `json:"draftId"`
	DraftVersion int64     `json:"draftVersion"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"createdAt"`
	Actor        string    `json:"actor"`
	Snapshot     int64     `json:"snapshot"`
}
