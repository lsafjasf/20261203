package main

import "time"

type FieldView struct {
	Key         string     `json:"key"`
	Label       string     `json:"label"`
	Type        string     `json:"type"`
	Required    bool       `json:"required"`
	Sensitive   bool       `json:"sensitive"`
	SourceRef   string     `json:"sourceRef,omitempty"`
	Help        string     `json:"help,omitempty"`
	Options     []Option   `json:"options,omitempty"`
	Value       any        `json:"value"`
	Masked      bool       `json:"masked"`
	Confirmed   bool       `json:"confirmed"`
	Revision    int64      `json:"revision"`
	UpdatedAt   *time.Time `json:"updatedAt,omitempty"`
	UpdatedBy   string     `json:"updatedBy,omitempty"`
	ConfirmedAt *time.Time `json:"confirmedAt,omitempty"`
}

type PageView struct {
	DraftID      string        `json:"draftId"`
	Applicant    string        `json:"applicant"`
	Page         PageSchema    `json:"page"`
	PageNumber   int           `json:"pageNumber"`
	TotalPages   int           `json:"totalPages"`
	PreviousPage string        `json:"previousPage,omitempty"`
	NextPage     string        `json:"nextPage,omitempty"`
	Revision     int64         `json:"revision"`
	Fields       []FieldView   `json:"fields"`
	Approval     ApprovalState `json:"approval"`
	Source       SourceSummary `json:"source"`
	VersionCount int           `json:"versionCount"`
}

type SourceSummary struct {
	Kind      string     `json:"kind"`
	Version   int        `json:"version"`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
}

type DraftOverview struct {
	ID              string         `json:"id"`
	Applicant       string         `json:"applicant"`
	Revision        int64          `json:"revision"`
	UpdatedAt       time.Time      `json:"updatedAt"`
	Approval        ApprovalState  `json:"approval"`
	CompletedFields int            `json:"completedFields"`
	TotalFields     int            `json:"totalFields"`
	ConfirmedFields int            `json:"confirmedFields"`
	PageProgress    []PageProgress `json:"pageProgress"`
}

type PageProgress struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Completed int    `json:"completed"`
	Total     int    `json:"total"`
	Confirmed int    `json:"confirmed"`
}

type FieldEdit struct {
	Value        any   `json:"value"`
	BaseRevision int64 `json:"baseRevision"`
}

type SavePageRequest struct {
	Page    string               `json:"page"`
	Actor   string               `json:"actor"`
	Fields  map[string]FieldEdit `json:"fields"`
	Confirm map[string]bool      `json:"confirm"`
}

type FieldChange struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Revision  int64  `json:"revision"`
	Confirmed bool   `json:"confirmed"`
	Sensitive bool   `json:"sensitive"`
}

type FieldConflict struct {
	Key              string     `json:"key"`
	Label            string     `json:"label"`
	Sensitive        bool       `json:"sensitive"`
	CurrentValue     any        `json:"currentValue"`
	SubmittedValue   any        `json:"submittedValue"`
	CurrentRevision  int64      `json:"currentRevision"`
	CurrentUpdatedBy string     `json:"currentUpdatedBy"`
	CurrentUpdatedAt *time.Time `json:"currentUpdatedAt,omitempty"`
}

type SavePageResult struct {
	Revision    int64           `json:"revision"`
	Snapshot    int64           `json:"snapshot"`
	SavedFields []FieldChange   `json:"savedFields"`
	Conflicts   []FieldConflict `json:"conflicts"`
}

type SourceRefreshRequest struct {
	Actor   string         `json:"actor"`
	Updates map[string]any `json:"updates"`
}

type SourceRefreshResult struct {
	Revision         int64         `json:"revision"`
	SourceVersion    int           `json:"sourceVersion"`
	UpdatedFields    []FieldChange `json:"updatedFields"`
	SkippedConfirmed []FieldChange `json:"skippedConfirmed"`
	Snapshot         int64         `json:"snapshot"`
}

type HistoryEntry struct {
	Version        int64     `json:"version"`
	CreatedAt      time.Time `json:"createdAt"`
	Actor          string    `json:"actor"`
	Reason         string    `json:"reason"`
	ChangedFields  []string  `json:"changedFields"`
	ApprovalStatus string    `json:"approvalStatus"`
}

type SnapshotView struct {
	Version   int64                `json:"version"`
	CreatedAt time.Time            `json:"createdAt"`
	Actor     string               `json:"actor"`
	Reason    string               `json:"reason"`
	Fields    map[string]FieldView `json:"fields"`
}

type PrefillCandidate struct {
	FieldKey   string  `json:"fieldKey"`
	Label      string  `json:"label"`
	Value      any     `json:"value"`
	Masked     bool    `json:"masked"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
}

type PrefillResult struct {
	DraftID     string             `json:"draftId"`
	Page        string             `json:"page"`
	Source      string             `json:"source"`
	GeneratedAt time.Time          `json:"generatedAt"`
	Candidates  []PrefillCandidate `json:"candidates"`
}

type SubmitRequest struct {
	Actor           string `json:"actor"`
	IdempotencyKey  string `json:"idempotencyKey"`
	SimulateFailure bool   `json:"simulateFailure"`
}

type ValidationIssue struct {
	FieldKey string `json:"fieldKey"`
	Label    string `json:"label"`
	Code     string `json:"code"`
	Message  string `json:"message"`
}

type SubmitResult struct {
	Status         string            `json:"status"`
	Approval       ApprovalState     `json:"approval"`
	Validation     []ValidationIssue `json:"validation"`
	Replayed       bool              `json:"replayed"`
	Recoverable    bool              `json:"recoverable"`
	IdempotencyKey string            `json:"idempotencyKey"`
	Message        string            `json:"message,omitempty"`
}
