// Package domain defines the immutable-ish core entities of the content safety
// appeal workflow: original moderation outputs, bound rule versions and hit
// fragments, partial revisions, appeals and append-only decision history.
package domain

import (
	"errors"
	"time"
)

// Sentinel errors mapped to HTTP status codes by the web layer.
var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrBadRequest   = errors.New("bad request")
	ErrVersionStale = errors.New("optimistic version mismatch")
)

const (
	DetectorLocalMock = "local-mock/v1"

	OutputBlocked = "blocked"

	AppealPending  = "pending"
	AppealApproved = "approved"
	AppealRejected = "rejected"

	VerdictApproved = "approved"
	VerdictRejected = "rejected"
)

// Category is a content-safety classification served by the local mock.
type Category struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Severity string `json:"severity"`
	Color    string `json:"color"`
	Hint     string `json:"hint"`
}

// Rule is one rule inside an immutable RuleVersion snapshot.
type Rule struct {
	ID               string   `json:"id"`
	Category         string   `json:"category"`
	Name             string   `json:"name"`
	Severity         string   `json:"severity"`
	Action           string   `json:"action"`
	Keywords         []string `json:"keywords"`
	SafeReplacements []string `json:"safeReplacements,omitempty"`
	Advice           string   `json:"advice,omitempty"`
}

// RuleVersion is an immutable, versioned snapshot of the rule set. Rules never
// mutate in place; rollback only moves the active pointer.
type RuleVersion struct {
	Version     string    `json:"version"`
	Label       string    `json:"label"`
	PublishedAt time.Time `json:"publishedAt"`
	Detector    string    `json:"detector"`
	Rules       []Rule    `json:"rules"`
}

// RulesFile is the on-disk rule catalog (data/rules.json).
type RulesFile struct {
	CurrentVersion string        `json:"currentVersion"`
	Versions       []RuleVersion `json:"versions"`
}

// HitFragment is one命中片段 produced by the mock detector. Offsets are rune
// indices into the original text. It doubles as an editable fragment: the
// appeal may only submit revisions anchored to one of these.
type HitFragment struct {
	ID          string `json:"id"`
	RuleID      string `json:"ruleId"`
	RuleVersion string `json:"ruleVersion"`
	Category    string `json:"category"`
	Start       int    `json:"start"`
	End         int    `json:"end"`
	Text        string `json:"text"`
	Matched     string `json:"matched"`
	Context     string `json:"context"`
	Editable    bool   `json:"editable"`
	Suggestion  string `json:"suggestion,omitempty"`
}

// OriginalOutput is the frozen moderation result for an intercepted text. It
// binds the original text, the exact rule version and every hit fragment.
// Once written it is never modified.
type OriginalOutput struct {
	ID          string        `json:"id"`
	ContentID   string        `json:"contentId"`
	Author      string        `json:"author"`
	Title       string        `json:"title,omitempty"`
	Text        string        `json:"text"`
	Decision    string        `json:"decision"`
	Detector    string        `json:"detector"`
	RuleVersion string        `json:"ruleVersion"`
	Categories  []string      `json:"categories"`
	Hits        []HitFragment `json:"hits"`
	OutputHash  string        `json:"outputHash"`
	CreatedAt   time.Time     `json:"createdAt"`
}

// Revision is one submitted affected part: a modification anchored to a bound
// hit fragment. The service accepts nothing else as appeal content.
type Revision struct {
	FragmentID string `json:"fragmentId"`
	Original   string `json:"original"`
	Revised    string `json:"revised"`
	Reason     string `json:"reason,omitempty"`
}

// RecheckHit is an advisory mock re-scan result of the reconstructed text.
type RecheckHit struct {
	RuleID   string `json:"ruleId"`
	Category string `json:"category"`
	Text     string `json:"text"`
}

// DecisionRecord is one reviewer decision. Only the winning CAS transition
// becomes Appeal.FinalDecision; every accepted decision is appended to History.
type DecisionRecord struct {
	ID              string    `json:"id"`
	Reviewer        string    `json:"reviewer"`
	Verdict         string    `json:"verdict"`
	Note            string    `json:"note,omitempty"`
	ScopeRuleIDs    []string  `json:"scopeRuleIds,omitempty"`
	ExpectedVersion int       `json:"expectedVersion,omitempty"`
	Won             bool      `json:"won"`
	CreatedAt       time.Time `json:"createdAt"`
}

// Appeal binds an OriginalOutput to its rule version and hit fragments and
// carries the partial revisions plus the append-only decision history.
type Appeal struct {
	ID                string           `json:"id"`
	OriginalOutputID  string           `json:"originalOutputId"`
	Appellant         string           `json:"appellant"`
	Reason            string           `json:"reason,omitempty"`
	RuleVersion       string           `json:"ruleVersion"`
	Bindings          []HitFragment    `json:"bindings"`
	Revisions         []Revision       `json:"revisions"`
	ReconstructedText string           `json:"reconstructedText"`
	Recheck           []RecheckHit     `json:"recheck,omitempty"`
	Status            string           `json:"status"`
	Version           int              `json:"version"`
	FinalDecision     *DecisionRecord  `json:"finalDecision,omitempty"`
	History           []DecisionRecord `json:"history"`
	CreatedAt         time.Time        `json:"createdAt"`
	UpdatedAt         time.Time        `json:"updatedAt"`
}

// Revocation records that an appeal approval revoked exactly one rule.
type Revocation struct {
	RuleID        string    `json:"ruleId"`
	AppealID      string    `json:"appealId"`
	Reviewer      string    `json:"reviewer"`
	Note          string    `json:"note,omitempty"`
	LinkedAppeals []string  `json:"linkedAppeals,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

// RollbackRecord is an immutable audit entry for a rule-version rollback.
// Rollback moves the active pointer only; it never rewrites appeals/history.
type RollbackRecord struct {
	ID          string    `json:"id"`
	FromVersion string    `json:"fromVersion"`
	ToVersion   string    `json:"toVersion"`
	Actor       string    `json:"actor"`
	Reason      string    `json:"reason,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// AuditEntry is one JSONL operation-log line (operator + action + detail).
type AuditEntry struct {
	ID     string         `json:"id"`
	At     time.Time      `json:"at"`
	Action string         `json:"action"`
	Actor  string         `json:"actor"`
	Detail map[string]any `json:"detail,omitempty"`
}

// State is the runtime JSON document persisted as data/state.json.
type State struct {
	Seeded            bool                       `json:"seeded"`
	ActiveRuleVersion string                     `json:"activeRuleVersion"`
	Seq               int                        `json:"seq"`
	Outputs           map[string]*OriginalOutput `json:"outputs"`
	Appeals           map[string]*Appeal         `json:"appeals"`
	Revocations       map[string]Revocation      `json:"revocations"`
	Rollbacks         []RollbackRecord           `json:"rollbacks"`
}

// NewState returns an initialized empty state.
func NewState(activeVersion string) *State {
	return &State{
		ActiveRuleVersion: activeVersion,
		Outputs:           map[string]*OriginalOutput{},
		Appeals:           map[string]*Appeal{},
		Revocations:       map[string]Revocation{},
	}
}
