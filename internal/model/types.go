package model

import "time"

const (
	ArrivalNewIssue          = "new_issue"
	ArrivalKnownIssue        = "known_issue"
	ArrivalFingerprintChange = "fingerprint_changed"
	ArrivalDuplicate         = "duplicate"
)

// IngestInput is accepted by the ingestion API. Timestamp is the time the
// failure happened; ReceivedAt is when the collector received it.
type IngestInput struct {
	EventID       string         `json:"event_id,omitempty"`
	ID            string         `json:"id,omitempty"`
	DedupeKey     string         `json:"dedupe_key,omitempty"`
	RetryID       string         `json:"retry_id,omitempty"`
	Timestamp     time.Time      `json:"timestamp"`
	ReceivedAt    time.Time      `json:"received_at,omitempty"`
	Level         string         `json:"level,omitempty"`
	ExceptionType string         `json:"exception_type"`
	Source        string         `json:"source"`
	Message       string         `json:"message"`
	StackTrace    string         `json:"stack_trace,omitempty"`
	Template      string         `json:"template,omitempty"`
	Fingerprint   string         `json:"fingerprint,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
}

// Event is a unique raw log. Accepted events are never rewritten except for
// filling derived grouping fields.
type Event struct {
	ID            string         `json:"id"`
	ExternalID    string         `json:"event_id,omitempty"`
	DedupeKey     string         `json:"dedupe_key"`
	Timestamp     time.Time      `json:"timestamp"`
	ReceivedAt    time.Time      `json:"received_at"`
	Level         string         `json:"level"`
	ExceptionType string         `json:"exception_type"`
	Source        string         `json:"source"`
	Message       string         `json:"message"`
	StackTrace    string         `json:"stack_trace,omitempty"`
	Template      string         `json:"template"`
	Fingerprint   string         `json:"fingerprint"`
	GroupID       string         `json:"group_id"`
	CanonicalKey  string         `json:"canonical_key"`
	Arrival       string         `json:"arrival"`
	Metadata      map[string]any `json:"metadata,omitempty"`
}

type Classification struct {
	Category   string  `json:"category"`
	Severity   string  `json:"severity"`
	Title      string  `json:"title"`
	Evidence   string  `json:"evidence"`
	Confidence float64 `json:"confidence"`
	Generator  string  `json:"generator"`
}

type Representative struct {
	EventID    string    `json:"event_id"`
	Timestamp  time.Time `json:"timestamp"`
	Level      string    `json:"level"`
	Message    string    `json:"message"`
	StackTrace string    `json:"stack_trace,omitempty"`
	Reason     string    `json:"reason"`
}

type FingerprintRecord struct {
	Fingerprint   string    `json:"fingerprint"`
	GroupID       string    `json:"group_id"`
	CanonicalKey  string    `json:"canonical_key"`
	ExceptionType string    `json:"exception_type"`
	Source        string    `json:"source"`
	Template      string    `json:"template"`
	FirstSeen     time.Time `json:"first_seen"`
	LastSeen      time.Time `json:"last_seen"`
	Count         int       `json:"count"`
	Current       bool      `json:"current"`
}

type GroupSnapshot struct {
	GroupID            string    `json:"group_id"`
	CanonicalKey       string    `json:"canonical_key"`
	PrimaryFingerprint string    `json:"primary_fingerprint"`
	Fingerprints       []string  `json:"fingerprints"`
	ExceptionType      string    `json:"exception_type"`
	Source             string    `json:"source"`
	Template           string    `json:"template"`
	FirstSeen          time.Time `json:"first_seen"`
	LastSeen           time.Time `json:"last_seen"`
	Count              int       `json:"count"`
	EventIDs           []string  `json:"event_ids"`
}

const (
	MergeActive = "active"
	MergeSplit  = "split"
)

type MergeRecord struct {
	ID             string          `json:"id"`
	CreatedAt      time.Time       `json:"created_at"`
	TargetGroupID  string          `json:"target_group_id"`
	SourceGroupIDs []string        `json:"source_group_ids"`
	Status         string          `json:"status"`
	SplitAt        *time.Time      `json:"split_at,omitempty"`
	Before         []GroupSnapshot `json:"before"`
}

type Group struct {
	ID                 string              `json:"id"`
	CanonicalKey       string              `json:"canonical_key"`
	PrimaryFingerprint string              `json:"primary_fingerprint"`
	Fingerprints       []FingerprintRecord `json:"fingerprints"`
	ExceptionType      string              `json:"exception_type"`
	Source             string              `json:"source"`
	Template           string              `json:"template"`
	Summary            string              `json:"summary"`
	Classification     Classification      `json:"classification"`
	Representative     Representative      `json:"representative_log"`
	FirstSeen          time.Time           `json:"first_seen"`
	LastSeen           time.Time           `json:"last_seen"`
	Count              int                 `json:"count"`
	LatestArrival      string              `json:"latest_arrival"`
	Merged             bool                `json:"merged"`
	MergeID            string              `json:"merge_id,omitempty"`
	MergedFrom         []string            `json:"merged_from,omitempty"`
	EventIDs           []string            `json:"-"`
}

type IngestResult struct {
	Index               int    `json:"index"`
	EventID             string `json:"event_id"`
	Duplicate           bool   `json:"duplicate"`
	Arrival             string `json:"arrival"`
	GroupID             string `json:"group_id,omitempty"`
	Fingerprint         string `json:"fingerprint,omitempty"`
	PreviousFingerprint string `json:"previous_fingerprint,omitempty"`
	Template            string `json:"template,omitempty"`
	Message             string `json:"message,omitempty"`
}

type IngestBatchResult struct {
	Accepted   int            `json:"accepted"`
	Duplicates int            `json:"duplicates"`
	Results    []IngestResult `json:"results"`
}

type Stats struct {
	Events       int `json:"events"`
	Groups       int `json:"groups"`
	BaseGroups   int `json:"base_groups"`
	MergedGroups int `json:"merged_groups"`
	Fingerprints int `json:"fingerprints"`
	ActiveMerges int `json:"active_merges"`
}

type Bucket struct {
	ExceptionType string `json:"exception_type"`
	Source        string `json:"source"`
	Groups        int    `json:"groups"`
	Events        int    `json:"events"`
}
