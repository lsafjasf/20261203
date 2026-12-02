package model

import (
	"errors"
	"time"
)

const (
	FieldTitle       = "title"
	FieldComponent   = "component"
	FieldSeverity    = "severity"
	FieldFrequency   = "frequency"
	FieldEnvironment = "environment"
	FieldDescription = "description"
	FieldSteps       = "steps"
	FieldExpected    = "expected"
	FieldActual      = "actual"
	FieldImpact      = "impactScope"
)

// FieldOrder is the canonical display and review order used by the API and UI.
var FieldOrder = []string{
	FieldTitle,
	FieldComponent,
	FieldSeverity,
	FieldFrequency,
	FieldEnvironment,
	FieldDescription,
	FieldSteps,
	FieldExpected,
	FieldActual,
	FieldImpact,
}

var RequiredFields = []string{
	FieldTitle,
	FieldDescription,
	FieldComponent,
	FieldSeverity,
	FieldImpact,
}

var fieldSet = func() map[string]bool {
	out := make(map[string]bool, len(FieldOrder))
	for _, name := range FieldOrder {
		out[name] = true
	}
	return out
}()

func IsField(name string) bool { return fieldSet[name] }

func Required(name string) bool {
	for _, field := range RequiredFields {
		if field == name {
			return true
		}
	}
	return false
}

const (
	SuggestionPending    = "pending"
	SuggestionAccepted   = "accepted"
	SuggestionRejected   = "rejected"
	SuggestionSuperseded = "superseded"
)

type Suggestion struct {
	Field       string    `json:"field"`
	Value       string    `json:"value"`
	Confidence  float64   `json:"confidence"`
	Reason      string    `json:"reason"`
	Status      string    `json:"status"`
	GeneratedAt time.Time `json:"generatedAt"`
}

type FieldState struct {
	Value      string      `json:"value"`
	Source     string      `json:"source,omitempty"`
	SourceID   string      `json:"sourceId,omitempty"`
	Locked     bool        `json:"locked"`
	Confirmed  bool        `json:"confirmed"`
	UpdatedAt  time.Time   `json:"updatedAt"`
	Suggestion *Suggestion `json:"suggestion,omitempty"`
}

type Source struct {
	ID                string     `json:"id"`
	Kind              string     `json:"kind"`
	From              string     `json:"from"`
	Subject           string     `json:"subject"`
	Body              string     `json:"body"`
	MessageID         string     `json:"messageId,omitempty"`
	ReceivedAt        time.Time  `json:"receivedAt"`
	AddedAt           time.Time  `json:"addedAt"`
	Withdrawn         bool       `json:"withdrawn"`
	WithdrawnAt       *time.Time `json:"withdrawnAt,omitempty"`
	WithdrawalReason  string     `json:"withdrawalReason,omitempty"`
	DuplicateScore    float64    `json:"duplicateScore,omitempty"`
	DuplicateStrategy string     `json:"duplicateStrategy,omitempty"`
}

const (
	ConflictCompeting = "competing_value"
	ConflictLocked    = "locked_field"

	ConflictOpen     = "open"
	ConflictResolved = "resolved"
)

type Conflict struct {
	ID               string     `json:"id"`
	Field            string     `json:"field"`
	Kind             string     `json:"kind"`
	ExistingValue    string     `json:"existingValue"`
	IncomingValue    string     `json:"incomingValue"`
	ExistingSource   string     `json:"existingSource,omitempty"`
	IncomingSource   string     `json:"incomingSource,omitempty"`
	IncomingSourceID string     `json:"incomingSourceId,omitempty"`
	Actor            string     `json:"actor,omitempty"`
	Status           string     `json:"status"`
	Resolution       string     `json:"resolution,omitempty"`
	ResolvedBy       string     `json:"resolvedBy,omitempty"`
	ResolvedAt       *time.Time `json:"resolvedAt,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	Note             string     `json:"note,omitempty"`
}

type Evidence struct {
	ID          string    `json:"id"`
	ReportID    string    `json:"reportId"`
	Name        string    `json:"name"`
	Note        string    `json:"note,omitempty"`
	ContentType string    `json:"contentType,omitempty"`
	Size        int64     `json:"size"`
	SHA256      string    `json:"sha256,omitempty"`
	StoredPath  string    `json:"storedPath,omitempty"`
	URL         string    `json:"url,omitempty"`
	AddedBy     string    `json:"addedBy"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Withdrawal struct {
	ID              string    `json:"id"`
	ReportID        string    `json:"reportId"`
	SourceID        string    `json:"sourceId"`
	SourceSubject   string    `json:"sourceSubject,omitempty"`
	Actor           string    `json:"actor"`
	Reason          string    `json:"reason"`
	ClearedFields   []string  `json:"clearedFields,omitempty"`
	ProtectedFields []string  `json:"protectedFields,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
}

type Report struct {
	ID          string                 `json:"id"`
	MatchKey    string                 `json:"matchKey"`
	MatchBasis  string                 `json:"matchBasis"`
	Version     int                    `json:"version"`
	Status      string                 `json:"status"`
	Fields      map[string]*FieldState `json:"fields"`
	Sources     []Source               `json:"sources"`
	Conflicts   []Conflict             `json:"conflicts"`
	EvidenceIDs []string               `json:"evidenceIds"`
	CreatedAt   time.Time              `json:"createdAt"`
	UpdatedAt   time.Time              `json:"updatedAt"`
	LastActor   string                 `json:"lastActor,omitempty"`
}

type Email struct {
	ID         string            `json:"id"`
	ReportID   string            `json:"reportId"`
	From       string            `json:"from"`
	Subject    string            `json:"subject"`
	Body       string            `json:"body"`
	MessageID  string            `json:"messageId,omitempty"`
	Fields     map[string]string `json:"fields,omitempty"`
	ReceivedAt time.Time         `json:"receivedAt"`
	IngestedAt time.Time         `json:"ingestedAt"`
	Duplicate  bool              `json:"duplicate"`
	MatchScore float64           `json:"matchScore,omitempty"`
	Strategy   string            `json:"strategy,omitempty"`
}

type Version struct {
	ID        string         `json:"id"`
	ReportID  string         `json:"reportId"`
	Number    int            `json:"number"`
	Reason    string         `json:"reason"`
	Actor     string         `json:"actor"`
	CreatedAt time.Time      `json:"createdAt"`
	Snapshot  ReportSnapshot `json:"snapshot"`
}

type ReportSnapshot struct {
	MatchKey    string                 `json:"matchKey"`
	Version     int                    `json:"version"`
	Status      string                 `json:"status"`
	Fields      map[string]*FieldState `json:"fields"`
	Sources     []Source               `json:"sources"`
	Conflicts   []Conflict             `json:"conflicts"`
	EvidenceIDs []string               `json:"evidenceIds"`
}

type ReportSummary struct {
	ID              string    `json:"id"`
	Title           string    `json:"title"`
	Component       string    `json:"component"`
	Severity        string    `json:"severity"`
	Status          string    `json:"status"`
	MatchKey        string    `json:"matchKey"`
	Version         int       `json:"version"`
	SourceCount     int       `json:"sourceCount"`
	ActiveSources   int       `json:"activeSources"`
	Duplicate       bool      `json:"duplicate"`
	OpenConflicts   int       `json:"openConflicts"`
	MissingRequired int       `json:"missingRequired"`
	PendingSuggest  int       `json:"pendingSuggestions"`
	ImpactScope     string    `json:"impactScope"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type Stats struct {
	Reports       int `json:"reports"`
	NeedsReview   int `json:"needsReview"`
	Confirmed     int `json:"confirmed"`
	Withdrawn     int `json:"withdrawn"`
	Duplicates    int `json:"duplicates"`
	OpenConflicts int `json:"openConflicts"`
	Versions      int `json:"versions"`
	Evidence      int `json:"evidence"`
	Withdrawals   int `json:"withdrawals"`
}

var ErrNotFound = errors.New("not found")
var ErrConflict = errors.New("state conflict")
var ErrLocked = errors.New("field is locked")
var ErrInvalid = errors.New("invalid input")
