package models

import "time"

// Thread is an incoming code-review comment thread (one JSON file per thread).
// Multiple threads may point at the same file/line and get merged into one Finding.
type Thread struct {
	ID        string    `json:"id"`
	File      string    `json:"file"`
	Line      int       `json:"line"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Source preserves the provenance of a thread that contributed to a finding.
type Source struct {
	ThreadID  string    `json:"threadId"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Field values recorded in finding versions.
const (
	FieldComment  = "comment"
	FieldCategory = "category"
	FieldSeverity = "severity"
	FieldStatus   = "status"
)

// Version is an immutable audit entry for a manual change on a finding.
type Version struct {
	Field     string    `json:"field"`
	OldValue  string    `json:"oldValue"`
	NewValue  string    `json:"newValue"`
	Author    string    `json:"author"`
	Reason    string    `json:"reason,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// ConflictAttempt records a concurrent edit that did not match the current value.
type ConflictAttempt struct {
	Author    string    `json:"author"`
	Field     string    `json:"field"`
	OldValue  string    `json:"oldValue"`
	NewValue  string    `json:"newValue"`
	BaseRev   int       `json:"baseRev"`
	CreatedAt time.Time `json:"createdAt"`
}

// Conflict flags a finding whose category/severity is being adjusted
// concurrently by multiple reviewers with divergent values.
type Conflict struct {
	Open      bool              `json:"open"`
	Attempts  []ConflictAttempt `json:"attempts"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

const (
	StatusOpen     = "open"
	StatusResolved = "resolved"
)

// Finding is the merged, human-classifiable review item persisted to JSON.
type Finding struct {
	ID                string     `json:"id"`
	File              string     `json:"file"`
	Line              int        `json:"line"`
	Category          string     `json:"category"`
	CategorySuggested string     `json:"categorySuggested"`
	Severity          string     `json:"severity"`
	SeveritySuggested string     `json:"severitySuggested"`
	SeverityLocked    bool       `json:"severityLocked"`
	Status            string     `json:"status"`
	ResolvedAt        *time.Time `json:"resolvedAt,omitempty"`
	ResolvedBy        string     `json:"resolvedBy,omitempty"`
	Stale             bool       `json:"stale"`
	Sources           []Source   `json:"sources"`
	Comment           string     `json:"comment"`
	CommentVersions   []Version  `json:"commentVersions"`
	Versions          []Version  `json:"versions"`
	Conflict          *Conflict  `json:"conflict,omitempty"`
	Revision          int        `json:"revision"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}

// FileState tracks the last scanned content hash of a source file.
type FileState struct {
	Hash      string    `json:"hash"`
	Lines     int       `json:"lines"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ScanState is persisted alongside findings and drives incremental scans.
type ScanState struct {
	Files       map[string]FileState `json:"files"`
	ThreadFiles map[string]time.Time `json:"threadFiles"`
	LastScanAt  *time.Time           `json:"lastScanAt,omitempty"`
	Scans       int                  `json:"scans"`
}

// ScanReport summarizes one scan run for the API/UI.
type ScanReport struct {
	ScannedAt       time.Time `json:"scannedAt"`
	ChangedFiles    []string  `json:"changedFiles"`
	DeletedFiles    []string  `json:"deletedFiles"`
	ThreadsLoaded   int       `json:"threadsLoaded"`
	FindingsAdded   int       `json:"findingsAdded"`
	FindingsMerged  int       `json:"findingsMerged"`
	FindingsStale   int       `json:"findingsStale"`
	SkippedResolved int       `json:"skippedResolved"`
	DurationMS      int64     `json:"durationMs"`
}

// StoreFile is the on-disk JSON envelope.
type StoreFile struct {
	Findings  []*Finding `json:"findings"`
	State     ScanState  `json:"state"`
	UpdatedAt time.Time  `json:"updatedAt"`
}
