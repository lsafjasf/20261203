// Package plan defines a tool action plan and its version hash.
//
// A plan binds together the tool name, its parameters, the permission scope
// required to run it and the time until which an approval stays valid.
// Every plan carries a stable SHA-256 hash (the "plan hash") that is computed
// over the canonical JSON encoding of its content. Any change to the tool,
// parameters or permission scope produces a different hash and therefore
// invalidates a previous approval.
package plan

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

// Plan is a single, fully described tool action awaiting confirmation.
type Plan struct {
	// Version is the human-readable plan version, equal to the first 12
	// hex characters of the hash and used on the confirmation page.
	Version string `json:"version"`
	// Hash is the full SHA-256 plan hash in hexadecimal form.
	Hash string `json:"hash"`
	// Tool is the tool/action name, e.g. "delete_file".
	Tool string `json:"tool"`
	// Params holds the tool parameters. Values must be JSON-encodable.
	Params map[string]any `json:"params"`
	// Scope is the permission scope bound to the plan.
	Scope Scope `json:"scope"`
	// ExpiresAt is the absolute expiry time of any approval for this plan.
	ExpiresAt time.Time `json:"expiresAt"`
}

// Scope describes the permission scope required to execute a plan.
type Scope struct {
	// Actions lists the permitted action names, e.g. ["file:delete"].
	Actions []string `json:"actions"`
	// Resources lists the affected resource identifiers, e.g. file paths.
	Resources []string `json:"resources"`
}

// canonicalContent is the hash input. It deliberately excludes the derived
// fields (Version/Hash) so the hash depends only on plan content.
type canonicalContent struct {
	Tool      string         `json:"tool"`
	Params    map[string]any `json:"params"`
	Scope     Scope          `json:"scope"`
	ExpiresAt time.Time      `json:"expiresAt"`
}

// New builds a plan from raw action data and binds a permission scope and an
// expiry computed from ttl relative to now.
func New(tool string, params map[string]any, scope Scope, now time.Time, ttl time.Duration) (Plan, error) {
	if tool == "" {
		return Plan{}, fmt.Errorf("plan: tool name is required")
	}
	if ttl <= 0 {
		return Plan{}, fmt.Errorf("plan: ttl must be positive")
	}
	p := Plan{
		Tool:      tool,
		Params:    params,
		Scope:     scope,
		ExpiresAt: now.UTC().Add(ttl).Truncate(time.Second),
	}
	hash, err := p.computeHash()
	if err != nil {
		return Plan{}, err
	}
	p.Hash = hash
	p.Version = hash[:12]
	return p, nil
}

// computeHash renders the canonical content with encoding/json, which emits
// map keys in sorted order, so the hash is stable for equal content.
func (p Plan) computeHash() (string, error) {
	content := canonicalContent{
		Tool:      p.Tool,
		Params:    p.Params,
		Scope:     p.Scope,
		ExpiresAt: p.ExpiresAt,
	}
	raw, err := json.Marshal(content)
	if err != nil {
		return "", fmt.Errorf("plan: canonical encode failed: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// VerifyHash reports whether the stored hash still matches the plan content.
// A mismatch means the plan (params or impact scope) was altered and any
// existing approval must no longer be honoured.
func (p Plan) VerifyHash() (bool, error) {
	want, err := p.computeHash()
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare([]byte(want), []byte(p.Hash)) == 1, nil
}

// Expired reports whether the plan's approval window has passed at time now.
func (p Plan) Expired(now time.Time) bool {
	return !now.UTC().Before(p.ExpiresAt)
}
