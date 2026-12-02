package model

import "time"

// Transform is a confirmed, user-controlled value transformation.
// Once confirmed it is never overwritten by recomputed suggestions.
type Transform struct {
	Kind string `json:"kind"` // none, upper, lower
}

// FieldMapping keeps both sides of a column mapping. When a name
// collides, both source fields are retained under unique aliases.
type FieldMapping struct {
	OutputAlias string    `json:"outputAlias"`
	LeftSource  string    `json:"leftSource,omitempty"`
	RightSource string    `json:"rightSource,omitempty"`
	Side        string    `json:"side"` // left, right, both(renamed)
	Enabled     bool      `json:"enabled"`
	Confirmed   bool      `json:"confirmed"`
	Transform   Transform `json:"transform"`
	Collision   bool      `json:"collision,omitempty"`
}

// Lock records the table-structure version and row identity set that
// must still hold when the merge is executed.
type Lock struct {
	LockedAt     time.Time `json:"lockedAt"`
	LeftVersion  string    `json:"leftVersion"`
	RightVersion string    `json:"rightVersion"`
	LeftRowIDs   []string  `json:"leftRowIds"`
	RightRowIDs  []string  `json:"rightRowIds"`
	LeftRowHash  string    `json:"leftRowHash"`
	RightRowHash string    `json:"rightRowHash"`
	Merged       bool      `json:"merged"`
}

// JoinConfig is persisted to JSON and holds mapping + rollback state.
type JoinConfig struct {
	ID        string         `json:"id"`
	LeftName  string         `json:"leftName"`
	RightName string         `json:"rightName"`
	LeftKeys  []string       `json:"leftKeys"`
	RightKeys []string       `json:"rightKeys"`
	JoinType  string         `json:"joinType"`
	Mappings  []FieldMapping `json:"mappings"`
	Lock      *Lock          `json:"lock,omitempty"`
	UpdatedAt time.Time      `json:"updatedAt"`
}

// PreviewResult is the recomputed merge preview.
type PreviewResult struct {
	ConfigID           string         `json:"configId"`
	JoinType           string         `json:"joinType"`
	OutputColumns      []string       `json:"outputColumns"`
	Rows               []Row          `json:"rows"`
	TotalOutputRows    int            `json:"totalOutputRows"`
	LostLeftRows       int            `json:"lostLeftRows"`
	LostRightRows      int            `json:"lostRightRows"`
	DuplicateGroups    int            `json:"duplicateGroups"`
	OverriddenFields   []string       `json:"overriddenFields"`
	Risks              []JoinRisk     `json:"risks"`
	Mappings           []FieldMapping `json:"mappings"`
	StructurallyLocked bool           `json:"structurallyLocked"`
}

// RollbackPoint is the pre-merge snapshot enabling full batch rollback.
type RollbackPoint struct {
	ID         string    `json:"id"`
	CreatedAt  time.Time `json:"createdAt"`
	Reason     string    `json:"reason"`
	MergedRows []Row     `json:"mergedRows"`
	OutputCols []string  `json:"outputColumns"`
	ConfigID   string    `json:"configId"`
	JoinType   string    `json:"joinType"`
	Replayed   bool      `json:"replayed,omitempty"`
}

// MergeState is the single persisted merged dataset.
type MergeState struct {
	ConfigID   string         `json:"configId"`
	JoinType   string         `json:"joinType"`
	OutputCols []string       `json:"outputColumns"`
	Rows       []Row          `json:"rows"`
	MergedAt   time.Time      `json:"mergedAt"`
	Rollback   *RollbackPoint `json:"rollback,omitempty"`
}
