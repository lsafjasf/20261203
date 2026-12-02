package store

import "time"

// Report is a single defect feedback report. Nothing on it is physically
// deleted when it is merged, withdrawn or split: withdrawn evidence is only
// flagged so the rest of the report stays intact.
type Report struct {
	ID          string       `json:"id"`
	Source      string       `json:"source"`
	Symptom     string       `json:"symptom"`
	Version     string       `json:"version"`
	Path        string       `json:"path"`
	Repro       Repro        `json:"repro"`
	Attachments []Attachment `json:"attachments"`
	Withdrawn   bool         `json:"withdrawn"`
	CreatedAt   time.Time    `json:"createdAt"`
}

// Repro holds the reproduction conditions of a report. These survive merging
// and are copied verbatim into any split snapshot.
type Repro struct {
	Steps    string            `json:"steps"`
	Env      string            `json:"env"`
	Expected string            `json:"expected"`
	Actual   string            `json:"actual"`
	Meta     map[string]string `json:"meta,omitempty"`
}

// Attachment is one piece of evidence attached to a report. Withdrawing an
// attachment only hides that single piece of evidence.
type Attachment struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind"`
	ContentRef string    `json:"contentRef"`
	Withdrawn  bool      `json:"withdrawn"`
	CreatedAt  time.Time `json:"createdAt"`
}

// Cluster groups reports that reviewers decided are the same defect.
type Cluster struct {
	ID        string      `json:"id"`
	Title     string      `json:"title"`
	ReportIDs []string    `json:"reportIds"`
	Reason    string      `json:"reason"`
	Origin    MergeOrigin `json:"origin"`
	CreatedAt time.Time   `json:"createdAt"`
	UpdatedAt time.Time   `json:"updatedAt"`
	Comments  []Comment   `json:"comments"`
}

// MergeOrigin records whether a cluster came from a human review decision.
// Incremental scans never create or overwrite clusters, so only manual exists.
type MergeOrigin string

const (
	OriginManual MergeOrigin = "manual"
)

type Comment struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

// Candidate is a machine-suggested pair produced by the matching engine.
type Candidate struct {
	ReportA     string    `json:"reportA"`
	ReportB     string    `json:"reportB"`
	Score       float64   `json:"score"`
	Symptom     float64   `json:"symptomScore"`
	Version     float64   `json:"versionScore"`
	Path        float64   `json:"pathScore"`
	Reasons     []string  `json:"reasons"`
	Gaps        []string  `json:"evidenceGaps"`
	Status      string    `json:"status"`
	GeneratedAt time.Time `json:"generatedAt"`
}

// Snapshot is the immutable record written when a report is split back out of
// a cluster. It captures the full report plus its membership history.
type Snapshot struct {
	ID        string    `json:"id"`
	ClusterID string    `json:"clusterId"`
	Report    Report    `json:"report"`
	Reason    string    `json:"reason"`
	TakenAt   time.Time `json:"takenAt"`
}

// AuditEntry records every merge, split, comment and withdrawal action.
type AuditEntry struct {
	ID        string         `json:"id"`
	Action    string         `json:"action"`
	Actor     string         `json:"actor"`
	Detail    map[string]any `json:"detail,omitempty"`
	CreatedAt time.Time      `json:"createdAt"`
}
