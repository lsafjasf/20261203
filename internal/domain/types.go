package domain

import "time"

// Session is a conversation that owns a directed graph of branches.
type Session struct {
	ID           string            `json:"id"`
	Title        string            `json:"title"`
	CreatedAt    time.Time         `json:"createdAt"`
	UpdatedAt    time.Time         `json:"updatedAt"`
	ActiveBranch string            `json:"activeBranchId"`
	Metadata     map[string]string `json:"metadata,omitempty"`
}

// ModelConfig is an immutable per-branch model configuration snapshot.
// Historical branches keep their own snapshot and are never rewritten when
// the session configuration changes.
type ModelConfig struct {
	Provider     string            `json:"provider"`
	Model        string            `json:"model"`
	Temperature  float64           `json:"temperature"`
	MaxTokens    int               `json:"maxTokens"`
	SystemPrompt string            `json:"systemPrompt,omitempty"`
	Options      map[string]string `json:"options,omitempty"`
	Version      int               `json:"version"`
}

// Branch is a node in the directed branch graph. Parent links form the fork
// tree; MergeEdge records additional edges created by merges, making the
// overall structure a DAG.
type Branch struct {
	ID                   string      `json:"id"`
	SessionID            string      `json:"sessionId"`
	Name                 string      `json:"name"`
	ParentID             string      `json:"parentId,omitempty"`
	CreatedFromMessageID string      `json:"createdFromMessageId,omitempty"`
	CreatedAt            time.Time   `json:"createdAt"`
	ContextSnapshotID    string      `json:"contextSnapshotId"`
	ModelConfig          ModelConfig `json:"modelConfig"`
	Archived             bool        `json:"archived"`
	Color                string      `json:"color,omitempty"`
}

// ContextSnapshot freezes the message/retrieval context captured when a
// branch is created.
type ContextSnapshot struct {
	ID           string    `json:"id"`
	BranchID     string    `json:"branchId"`
	MessageIDs   []string  `json:"messageIds"`
	RetrievalIDs []string  `json:"retrievalIds"`
	CreatedAt    time.Time `json:"createdAt"`
}

// Message is a single conversation turn attached to one branch.
type Message struct {
	ID              string    `json:"id"`
	SessionID       string    `json:"sessionId"`
	BranchID        string    `json:"branchId"`
	ParentMessageID string    `json:"parentMessageId,omitempty"`
	Role            string    `json:"role"`
	Content         string    `json:"content"`
	ToolCallIDs     []string  `json:"toolCallIds,omitempty"`
	RetrievalID     string    `json:"retrievalId,omitempty"`
	CandidateIDs    []string  `json:"candidateIds,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
}

// RetrievalResult is a locally mocked retrieval result set.
type RetrievalResult struct {
	ID        string     `json:"id"`
	Query     string     `json:"query"`
	Documents []Document `json:"documents"`
	CreatedAt time.Time  `json:"createdAt"`
}

// Document is one mocked retrieved document.
type Document struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Snippet string  `json:"snippet"`
	Score   float64 `json:"score"`
	Source  string  `json:"source"`
}

// AnswerCandidate is a locally mocked candidate answer for a retrieval.
type AnswerCandidate struct {
	ID          string  `json:"id"`
	RetrievalID string  `json:"retrievalId"`
	Text        string  `json:"text"`
	Score       float64 `json:"score"`
	Rationale   string  `json:"rationale"`
}

// ToolCall records one tool invocation together with its side effects.
type ToolCall struct {
	ID          string         `json:"id"`
	MessageID   string         `json:"messageId"`
	BranchID    string         `json:"branchId"`
	Tool        string         `json:"tool"`
	Arguments   map[string]any `json:"arguments"`
	Status      string         `json:"status"`
	CreatedAt   time.Time      `json:"createdAt"`
	SideEffects []SideEffect   `json:"sideEffects"`
}

// SideEffect is an external effect of a tool call. On branch switch these are
// loaded from storage rather than re-executed.
type SideEffect struct {
	ID         string    `json:"id"`
	ToolCallID string    `json:"toolCallId"`
	Kind       string    `json:"kind"`
	Target     string    `json:"target"`
	EffectKey  string    `json:"effectKey"`
	Content    string    `json:"content"`
	Replayed   bool      `json:"replayed"`
	CreatedAt  time.Time `json:"createdAt"`
}

// MergeEdge records that branch SourceID was merged into branch TargetID.
type MergeEdge struct {
	ID          string     `json:"id"`
	SessionID   string     `json:"sessionId"`
	SourceID    string     `json:"sourceBranchId"`
	TargetID    string     `json:"targetBranchId"`
	BaseID      string     `json:"baseBranchId"`
	Status      string     `json:"status"`
	ConflictIDs []string   `json:"conflictIds,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	ResolvedAt  *time.Time `json:"resolvedAt,omitempty"`
}

// MergeConflict is persisted to conflicts.json and surfaced on the compare page.
type MergeConflict struct {
	ID             string     `json:"id"`
	MergeID        string     `json:"mergeId"`
	SessionID      string     `json:"sessionId"`
	Kind           string     `json:"kind"`
	EffectKey      string     `json:"effectKey,omitempty"`
	Target         string     `json:"target,omitempty"`
	SourceBranchID string     `json:"sourceBranchId"`
	TargetBranchID string     `json:"targetBranchId"`
	SourceValue    string     `json:"sourceValue"`
	TargetValue    string     `json:"targetValue"`
	Resolution     string     `json:"resolution"`
	CustomValue    string     `json:"customValue,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	ResolvedAt     *time.Time `json:"resolvedAt,omitempty"`
}
