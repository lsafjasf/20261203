package model

import (
	"encoding/json"
	"time"
)

// Transport error kinds recorded as evidence before any HTTP status exists.
const (
	ErrKindNone          = ""
	ErrKindContext       = "context"
	ErrKindTimeout       = "timeout"
	ErrKindConnection    = "connection"
	ErrKindTLS           = "tls"
	ErrKindBodyRead      = "body_read"
	ErrKindLocalTimeout  = "local_deadline"
	ErrKindRequestBuild  = "request_build"
	ErrKindUnknownDialer = "unknown_transport"
)

// Request is the normalized inbound model gateway request.
type Request struct {
	ID          string         `json:"id"`
	Version     string         `json:"version"`
	Scenario    string         `json:"scenario"`
	Model       string         `json:"model,omitempty"`
	Prompt      string         `json:"prompt,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
	RequestedAt time.Time      `json:"requested_at"`
}

// Envelope is the upstream wire contract. The upstream mock always speaks this
// shape unless a scenario deliberately returns a malformed body.
type Envelope struct {
	RequestID string          `json:"request_id"`
	Version   string          `json:"version"`
	OK        bool            `json:"ok"`
	Data      json.RawMessage `json:"data,omitempty"`
	Error     *EnvelopeError  `json:"error,omitempty"`
}

// EnvelopeError is the structured error carried inside a valid envelope.
type EnvelopeError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Evidence captures every signal the classifier is allowed to look at.
type Evidence struct {
	TransportErrorKind string `json:"transport_error_kind"`
	TransportMessage   string `json:"transport_message,omitempty"`
	HTTPStatus         int    `json:"http_status"`
	RetryAfterHeader   string `json:"retry_after_header,omitempty"`
	ContentType        string `json:"content_type,omitempty"`
	BodySnippet        string `json:"body_snippet,omitempty"`
	EnvelopeParsed     bool   `json:"envelope_parsed"`
	EnvelopeRequestID  string `json:"envelope_request_id,omitempty"`
	EnvelopeVersion    string `json:"envelope_version,omitempty"`
	VersionMatch       bool   `json:"version_match"`
}

// Classification is the immutable result of classifying one attempt.
type Classification struct {
	Category   string `json:"category"`
	RetrySafe  string `json:"retry_safe"`
	Reason     string `json:"reason"`
	RetryAfter string `json:"retry_after_ms,omitempty"`
}

// Attempt records one call to the upstream, including its degradation source.
type Attempt struct {
	Seq                 int            `json:"seq"`
	StartedAt           time.Time      `json:"started_at"`
	LatencyMS           int64          `json:"latency_ms"`
	Evidence            Evidence       `json:"evidence"`
	Classification      Classification `json:"classification"`
	Action              string         `json:"action"` // retry | stop | accept
	UpstreamEnvelopeRaw string         `json:"upstream_envelope_raw,omitempty"`
}

// Record is the JSON document written once per request. A request has exactly
// one FinalCategory, even when several attempts were made.
type Record struct {
	Request          Request     `json:"request"`
	OriginalError    *Attempt    `json:"original_error,omitempty"`
	Attempts         []Attempt   `json:"attempts"`
	DegradationChain []ChainLink `json:"degradation_chain"`
	FinalCategory    string      `json:"final_category"`
	RetrySafety      string      `json:"retry_safety"`
	Disposition      string      `json:"disposition"`
	NeedsManual      bool        `json:"needs_manual"`
	ManualReason     string      `json:"manual_reason,omitempty"`
	FinalResponse    *Envelope   `json:"final_response,omitempty"`
	StartedAt        time.Time   `json:"started_at"`
	FinishedAt       time.Time   `json:"finished_at"`
}

// ChainLink describes one step of the retry/degradation path and explicitly
// marks whether the response produced at that step was discarded as stale.
type ChainLink struct {
	Seq              int    `json:"seq"`
	Scenario         string `json:"scenario"`
	Category         string `json:"category"`
	Action           string `json:"action"`
	ResponseVersion  string `json:"response_version,omitempty"`
	DiscardedAsStale bool   `json:"discarded_as_stale"`
	Note             string `json:"note,omitempty"`
}

// ManualItem is the entry stored in the manual handling queue file.
type ManualItem struct {
	RequestID    string     `json:"request_id"`
	Category     string     `json:"category"`
	RetrySafety  string     `json:"retry_safety"`
	Reason       string     `json:"reason"`
	Disposition  string     `json:"disposition"`
	RecordFile   string     `json:"record_file"`
	QueuedAt     time.Time  `json:"queued_at"`
	Resolved     bool       `json:"resolved"`
	ResolvedNote string     `json:"resolved_note,omitempty"`
	ResolvedAt   *time.Time `json:"resolved_at,omitempty"`
}
