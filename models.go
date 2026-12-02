package main

import "time"

type Role string

const (
	RoleAdmin        Role = "admin"
	RoleInvestigator Role = "investigator"
)

type TokenUsage struct {
	Input  int `json:"input"`
	Output int `json:"output"`
}

type ToolCall struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

type Span struct {
	ID         string         `json:"id"`
	TraceID    string         `json:"trace_id"`
	ParentID   string         `json:"parent_id,omitempty"`
	Name       string         `json:"name"`
	Kind       string         `json:"kind"`
	Status     string         `json:"status"`
	StartedAt  time.Time      `json:"started_at"`
	DurationMS int64          `json:"duration_ms"`
	Model      string         `json:"model,omitempty"`
	Prompt     string         `json:"prompt,omitempty"`
	Output     string         `json:"output,omitempty"`
	Error      string         `json:"error,omitempty"`
	Tokens     TokenUsage     `json:"tokens"`
	Tool       *ToolCall      `json:"tool,omitempty"`
	Attributes map[string]any `json:"attributes,omitempty"`
}

type Trace struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Status      string    `json:"status"`
	StartedAt   time.Time `json:"started_at"`
	DurationMS  int64     `json:"duration_ms"`
	Model       string    `json:"model"`
	Environment string    `json:"environment"`
	Spans       []Span    `json:"spans"`
}

type FailedSpanRecord struct {
	TraceID      string    `json:"trace_id"`
	TraceName    string    `json:"trace_name"`
	SpanID       string    `json:"span_id"`
	SpanName     string    `json:"span_name"`
	Kind         string    `json:"kind"`
	Model        string    `json:"model,omitempty"`
	Status       string    `json:"status"`
	Error        string    `json:"error,omitempty"`
	Prompt       string    `json:"prompt,omitempty"`
	StartedAt    time.Time `json:"started_at"`
	DurationMS   int64     `json:"duration_ms"`
	LastObserved time.Time `json:"last_observed"`
}

type HashCorrelation struct {
	Hash      string    `json:"hash"`
	Token     string    `json:"token"`
	Kind      string    `json:"kind"`
	TraceID   string    `json:"trace_id"`
	SpanID    string    `json:"span_id,omitempty"`
	Field     string    `json:"field"`
	CreatedAt time.Time `json:"created_at"`
}

type AccessConfig struct {
	InvestigatorFields []string  `json:"investigator_fields"`
	UpdatedAt          time.Time `json:"updated_at"`
	UpdatedBy          string    `json:"updated_by"`
}

type FieldDefinition struct {
	Path  string `json:"path"`
	Label string `json:"label"`
	Group string `json:"group"`
}

type SessionInfo struct {
	Username string    `json:"username"`
	Role     Role      `json:"role"`
	Expires  time.Time `json:"expires_at"`
}

type AuditEvent struct {
	At       time.Time `json:"at"`
	Actor    string    `json:"actor"`
	Role     Role      `json:"role"`
	Action   string    `json:"action"`
	Target   string    `json:"target,omitempty"`
	Detail   string    `json:"detail,omitempty"`
	RemoteIP string    `json:"remote_ip,omitempty"`
}
