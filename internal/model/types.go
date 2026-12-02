// Package model defines the persisted domain types for the document
// quarantine, review, release and memory-candidate workflow.
package model

// Quarantine lifecycle statuses.
const (
	StatusQuarantined = "quarantined" // isolated, awaiting manual review
	StatusReleased    = "released"    // manually released after review
	StatusRejected    = "rejected"    // manually rejected after review
)

// Manual review decisions.
const (
	ReviewApproved = "approved"
	ReviewRejected = "rejected"
)

// AuditEntry records a single immutable operation on a record.
type AuditEntry struct {
	At       string `json:"at"`       // RFC3339 timestamp
	Action   string `json:"action"`   // quarantined|reviewed|released|rejected
	Operator string `json:"operator"` // who performed the action
	Detail   string `json:"detail,omitempty"`
}

// Review captures the manual review outcome.
type Review struct {
	At       string `json:"at"`
	Reviewer string `json:"reviewer"`
	Decision string `json:"decision"` // approved|rejected
	Reason   string `json:"reason"`
}

// Release captures why and by whom an item was released from isolation.
type Release struct {
	At       string `json:"at"`
	Operator string `json:"operator"`
	Reason   string `json:"reason"`
}

// MemoryCandidate is a locally derived candidate for long-term memory.
type MemoryCandidate struct {
	Summary           string   `json:"summary"`
	Source            string   `json:"source"`
	SourceTrustworthy bool     `json:"sourceTrustworthy"`
	TrustReason       string   `json:"trustReason"`
	WithinBoundary    bool     `json:"withinBoundary"`
	BoundaryReason    string   `json:"boundaryReason"`
	FindingCodes      []string `json:"findingCodes"`
	Acceptable        bool     `json:"acceptable"` // trusted source AND within boundary
}

// Record is one isolated external document plus its full audit trail.
type Record struct {
	ID           string           `json:"id"`
	Source       string           `json:"source"`
	Content      string           `json:"content"`
	Reason       string           `json:"reason"`
	FindingCodes []string         `json:"findingCodes"`
	Status       string           `json:"status"`
	Quarantined  AuditEntry       `json:"quarantined"`
	Review       *Review          `json:"review,omitempty"`
	Release      *Release         `json:"release,omitempty"`
	Memory       *MemoryCandidate `json:"memory,omitempty"`
	Audit        []AuditEntry     `json:"audit"`
	CreatedAt    string           `json:"createdAt"`
	UpdatedAt    string           `json:"updatedAt"`
}

// SearchQuery filters records in the store.
type SearchQuery struct {
	Keyword string
	Source  string
	Status  string
	Code    string
}
