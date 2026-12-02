package handoff

import "time"

// SchemaVersion is the only schema this service accepts. The executor must
// refuse (fall back) on anything else instead of guessing fields.
const SchemaVersion = "handoff/v1"

// Handoff is the unit of state passed between planner and executor agents.
type Handoff struct {
	SchemaVersion string    `json:"schemaVersion"`
	ID            string    `json:"id"`
	Goal          string    `json:"goal"`
	Constraints   []string  `json:"constraints"`
	Evidence      []string  `json:"evidence"`
	Pending       []string  `json:"pending"`
	PlanHash      string    `json:"planHash"`
	Owner         string    `json:"owner"`
	Status        string    `json:"status"` // open | leased | checkpointed | fallback | done
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// Lease enforces single-writer: only the token holder may mutate a handoff.
type Lease struct {
	HandoffID string    `json:"handoffId"`
	Holder    string    `json:"holder"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func (l *Lease) Expired(now time.Time) bool { return !now.Before(l.ExpiresAt) }

// Checkpoint is a planner-produced snapshot persisted as a JSON file.
type Checkpoint struct {
	HandoffID string    `json:"handoffId"`
	PlanHash  string    `json:"planHash"`
	Owner     string    `json:"owner"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"createdAt"`
}

// PermissionSnapshot records what an agent is allowed to do, as a JSON file.
type PermissionSnapshot struct {
	HandoffID string    `json:"handoffId"`
	Agent     string    `json:"agent"`
	Allow     []string  `json:"allow"`
	Deny      []string  `json:"deny"`
	CreatedAt time.Time `json:"createdAt"`
}

// ReviewVersion is one immutable version of a review supplement.
type ReviewVersion struct {
	Version   int       `json:"version"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

// ReviewLog keeps every supplement version; appends never overwrite.
type ReviewLog struct {
	HandoffID string          `json:"handoffId"`
	Versions  []ReviewVersion `json:"versions"`
}
