package main

import "time"

const (
	nodeGroup     = "group"
	nodeCondition = "condition"

	statusReady          = "ready"
	statusUpdated        = "updated"
	statusNeedsAttention = "needs_attention"
	statusRunning        = "running"

	leafActive       = "active"
	leafSourceUpdate = "source_updated"
	leafDenied       = "permission_revoked"
	leafInvalid      = "field_missing"
)

type FieldDef struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Permission  string   `json:"permission"`
	Unit        string   `json:"unit,omitempty"`
	Operators   []string `json:"operators"`
	Options     []string `json:"options,omitempty"`
	Description string   `json:"description"`
}

type Record struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Industry       string   `json:"industry"`
	Region         string   `json:"region"`
	Employees      int      `json:"employees"`
	Revenue        float64  `json:"revenue"`
	Health         int      `json:"health"`
	LastActiveDays int      `json:"lastActiveDays"`
	Owner          string   `json:"owner"`
	Status         string   `json:"status"`
	Tags           []string `json:"tags"`
	UpdatedAt      string   `json:"updatedAt"`
}

type TreeNode struct {
	ID       string      `json:"id"`
	Kind     string      `json:"kind"`
	Logic    string      `json:"logic,omitempty"`
	Children []*TreeNode `json:"children,omitempty"`
	Field    string      `json:"field,omitempty"`
	Operator string      `json:"operator,omitempty"`
	Value    any         `json:"value,omitempty"`
}

type ValidationIssue struct {
	NodeID   string `json:"nodeId,omitempty"`
	Field    string `json:"field,omitempty"`
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type ConditionStat struct {
	NodeID  string `json:"nodeId"`
	Matched int    `json:"matched"`
	Status  string `json:"status"`
}

type ScopeEstimate struct {
	Total          int             `json:"total"`
	Matched        int             `json:"matched"`
	Percent        float64         `json:"percent"`
	ConditionStats []ConditionStat `json:"conditionStats"`
	SourceRevision int             `json:"sourceRevision"`
	ComputedAt     time.Time       `json:"computedAt"`
}

type AmbiguityOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Field       string `json:"field"`
	Operator    string `json:"operator"`
	Value       any    `json:"value"`
}

type Ambiguity struct {
	ID          string            `json:"id"`
	NodeID      string            `json:"nodeId"`
	Phrase      string            `json:"phrase"`
	SelectedID  string            `json:"selectedId"`
	Options     []AmbiguityOption `json:"options"`
	Explanation string            `json:"explanation"`
}

type InterpretResponse struct {
	Query          string            `json:"query"`
	Title          string            `json:"title"`
	Tree           *TreeNode         `json:"tree"`
	Estimate       ScopeEstimate     `json:"estimate"`
	Issues         []ValidationIssue `json:"issues"`
	Ambiguities    []Ambiguity       `json:"ambiguities"`
	MockProvider   string            `json:"mockProvider"`
	Interpretation string            `json:"interpretation"`
	PreviewToken   string            `json:"previewToken,omitempty"`
	ExpiresAt      time.Time         `json:"expiresAt,omitempty"`
}

type PreviewResponse struct {
	Valid        bool              `json:"valid"`
	Tree         *TreeNode         `json:"tree"`
	Issues       []ValidationIssue `json:"issues"`
	Estimate     ScopeEstimate     `json:"estimate"`
	PreviewToken string            `json:"previewToken"`
	ExpiresAt    time.Time         `json:"expiresAt"`
}

type LeafSnapshot struct {
	NodeID       string    `json:"nodeId"`
	Field        string    `json:"field"`
	Operator     string    `json:"operator"`
	Value        any       `json:"value"`
	FieldVersion int       `json:"fieldVersion"`
	MatchedIDs   []string  `json:"matchedIds"`
	Status       string    `json:"status"`
	Message      string    `json:"message,omitempty"`
	ComputedAt   time.Time `json:"computedAt"`
}

type Invalidation struct {
	NodeID               string    `json:"nodeId"`
	Field                string    `json:"field"`
	Kind                 string    `json:"kind"`
	Message              string    `json:"message"`
	PreviousFieldVersion int       `json:"previousFieldVersion"`
	CurrentFieldVersion  int       `json:"currentFieldVersion"`
	At                   time.Time `json:"at"`
}

type Snapshot struct {
	ID                  string         `json:"id"`
	FilterID            string         `json:"filterId"`
	ConditionHash       string         `json:"conditionHash"`
	Tree                *TreeNode      `json:"tree"`
	SourceRevision      int            `json:"sourceRevision"`
	FieldVersions       map[string]int `json:"fieldVersions"`
	LeafResults         []LeafSnapshot `json:"leafResults"`
	ResultIDs           []string       `json:"resultIds"`
	MatchedCount        int            `json:"matchedCount"`
	TotalCount          int            `json:"totalCount"`
	RecalculatedNodeIDs []string       `json:"recalculatedNodeIds"`
	Invalidations       []Invalidation `json:"invalidations"`
	CreatedAt           time.Time      `json:"createdAt"`
	UpdatedAt           time.Time      `json:"updatedAt"`
}

type SavedFilter struct {
	ID                string        `json:"id"`
	OwnerID           string        `json:"ownerId"`
	Title             string        `json:"title"`
	Query             string        `json:"query"`
	Tree              *TreeNode     `json:"tree"`
	ConditionHash     string        `json:"conditionHash"`
	Status            string        `json:"status"`
	Estimate          ScopeEstimate `json:"estimate"`
	SnapshotID        string        `json:"snapshotId,omitempty"`
	LatestExecutionID string        `json:"latestExecutionId,omitempty"`
	RunCount          int           `json:"runCount"`
	CreatedAt         time.Time     `json:"createdAt"`
	UpdatedAt         time.Time     `json:"updatedAt"`
}

type ExecutionTask struct {
	ID            string    `json:"id"`
	FilterID      string    `json:"filterId"`
	OwnerID       string    `json:"ownerId"`
	ConditionHash string    `json:"conditionHash"`
	Status        string    `json:"status"`
	Stage         string    `json:"stage"`
	Progress      int       `json:"progress"`
	Message       string    `json:"message"`
	MatchedCount  int       `json:"matchedCount"`
	TotalCount    int       `json:"totalCount"`
	SnapshotID    string    `json:"snapshotId,omitempty"`
	Error         string    `json:"error,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
	StartedAt     time.Time `json:"startedAt,omitempty"`
	FinishedAt    time.Time `json:"finishedAt,omitempty"`
}

type RuntimeState struct {
	SourceRevision     int            `json:"sourceRevision"`
	FieldVersions      map[string]int `json:"fieldVersions"`
	RevokedPermissions []string       `json:"revokedPermissions"`
	PermissionVersion  int            `json:"permissionVersion"`
	LastChangeKind     string         `json:"lastChangeKind"`
	LastChangeField    string         `json:"lastChangeField,omitempty"`
	LastChangeAt       time.Time      `json:"lastChangeAt"`
}

type Viewer struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Role        string   `json:"role"`
	Initials    string   `json:"initials"`
	Permissions []string `json:"permissions"`
}
