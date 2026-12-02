package main

import "time"

const (
	PrivacyVersion = "privacy/v1"
	SnapshotSchema = "evaluation-snapshot/v1"
	MockResponder  = "local-mock/v1"
)

type FeedbackAction string

const (
	ActionAccepted FeedbackAction = "accepted"
	ActionModified FeedbackAction = "modified"
	ActionRejected FeedbackAction = "rejected"
)

func (a FeedbackAction) Valid() bool {
	switch a {
	case ActionAccepted, ActionModified, ActionRejected:
		return true
	default:
		return false
	}
}

func (a FeedbackAction) Label() string {
	switch a {
	case ActionAccepted:
		return "采纳"
	case ActionModified:
		return "修改"
	case ActionRejected:
		return "拒绝"
	default:
		return string(a)
	}
}

type SampleStatus string

const (
	StatusPending   SampleStatus = "pending"
	StatusApproved  SampleStatus = "approved"
	StatusRejected  SampleStatus = "review_rejected"
	StatusWithdrawn SampleStatus = "withdrawn"
)

type FeedbackInput struct {
	EventID       string     `json:"event_id"`
	Source        string     `json:"source"`
	SourceRef     string     `json:"source_ref"`
	Action        string     `json:"action"`
	Prompt        string     `json:"prompt"`
	Answer        string     `json:"answer"`
	RevisedAnswer string     `json:"revised_answer"`
	Comment       string     `json:"comment"`
	SubjectID     string     `json:"subject_id"`
	SubmittedAt   *time.Time `json:"submitted_at,omitempty"`
}

type Redaction struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

type FeedbackSample struct {
	ID               string         `json:"id"`
	EventID          string         `json:"event_id,omitempty"`
	Source           string         `json:"source"`
	SourceRef        string         `json:"source_ref,omitempty"`
	Action           FeedbackAction `json:"action"`
	Prompt           string         `json:"prompt"`
	Answer           string         `json:"answer"`
	RevisedAnswer    string         `json:"revised_answer,omitempty"`
	Comment          string         `json:"comment,omitempty"`
	SubjectPseudonym string         `json:"subject_pseudonym,omitempty"`
	PrivacyVersion   string         `json:"privacy_version"`
	Redactions       []Redaction    `json:"redactions"`
	DedupKey         string         `json:"dedup_key"`
	ContentHash      string         `json:"content_hash"`
	Status           SampleStatus   `json:"status"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	ReviewedBy       string         `json:"reviewed_by,omitempty"`
	ReviewedAt       *time.Time     `json:"reviewed_at,omitempty"`
	ReviewNote       string         `json:"review_note,omitempty"`
	PromotedAt       *time.Time     `json:"promoted_at,omitempty"`
	Withdrawal       *Withdrawal    `json:"withdrawal,omitempty"`
}

type Withdrawal struct {
	ID                  string    `json:"id"`
	SampleID            string    `json:"sample_id"`
	EventID             string    `json:"event_id,omitempty"`
	Source              string    `json:"source"`
	Reason              string    `json:"reason"`
	WithdrawnBy         string    `json:"withdrawn_by"`
	WithdrawnAt         time.Time `json:"withdrawn_at"`
	SnapshotInvalidated bool      `json:"snapshot_invalidated"`
}

type SourceActionStats struct {
	Accepted int `json:"accepted"`
	Modified int `json:"modified"`
	Rejected int `json:"rejected"`
}

type SourceStats struct {
	Source         string            `json:"source"`
	Incoming       int               `json:"incoming"`
	Accepted       int               `json:"accepted"`
	Duplicates     int               `json:"duplicates"`
	InvalidSource  int               `json:"invalid_source"`
	Pending        int               `json:"pending"`
	Approved       int               `json:"approved"`
	ReviewRejected int               `json:"review_rejected"`
	Withdrawn      int               `json:"withdrawn"`
	ByAction       SourceActionStats `json:"by_action"`
}

type SourceDistribution struct {
	SchemaVersion      string                 `json:"schema_version"`
	UpdatedAt          time.Time              `json:"updated_at"`
	TotalIncoming      int                    `json:"total_incoming"`
	TotalAccepted      int                    `json:"total_accepted"`
	TotalDuplicates    int                    `json:"total_duplicates"`
	TotalInvalidSource int                    `json:"total_invalid_source"`
	Sources            map[string]SourceStats `json:"sources"`
}

type SnapshotSample struct {
	ID              string         `json:"id"`
	Source          string         `json:"source"`
	Action          FeedbackAction `json:"action"`
	Status          SampleStatus   `json:"status"`
	Prompt          string         `json:"prompt"`
	Answer          string         `json:"answer"`
	ReferenceAnswer string         `json:"reference_answer,omitempty"`
	ContentHash     string         `json:"content_hash"`
}

type EvaluationSnapshot struct {
	SchemaVersion  string           `json:"schema_version"`
	SnapshotID     string           `json:"snapshot_id"`
	Version        int              `json:"version"`
	GeneratedAt    time.Time        `json:"generated_at"`
	Samples        []SnapshotSample `json:"samples"`
	InvalidatedIDs []string         `json:"invalidated_ids"`
}

type IngestResult struct {
	Sample     *FeedbackSample `json:"sample,omitempty"`
	Duplicate  bool            `json:"duplicate"`
	Reason     string          `json:"reason,omitempty"`
	ExistingID string          `json:"existing_id,omitempty"`
}

type ReviewRequest struct {
	Decision string `json:"decision"`
	Reviewer string `json:"reviewer"`
	Note     string `json:"note"`
}

type WithdrawRequest struct {
	Reason      string `json:"reason"`
	WithdrawnBy string `json:"withdrawn_by"`
}

type MockRequest struct {
	SampleID        string         `json:"sample_id,omitempty"`
	Prompt          string         `json:"prompt"`
	ReferenceAnswer string         `json:"reference_answer,omitempty"`
	Action          FeedbackAction `json:"action,omitempty"`
}

type MockResponse struct {
	Responder   string    `json:"responder"`
	Answer      string    `json:"answer"`
	Model       string    `json:"model"`
	GeneratedAt time.Time `json:"generated_at"`
	Rules       []string  `json:"rules"`
}

type RegressionResult struct {
	SampleID    string         `json:"sample_id"`
	Action      FeedbackAction `json:"action"`
	Request     MockRequest    `json:"request"`
	Response    MockResponse   `json:"response"`
	Score       float64        `json:"score"`
	Pass        bool           `json:"pass"`
	Verdict     string         `json:"verdict"`
	EvaluatedAt time.Time      `json:"evaluated_at"`
}
