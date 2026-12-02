package billing

import "time"

// EntryKind classifies ledger entries so that calls, retries, cache hits,
// tool fees, late usage and reversals are booked separately.
type EntryKind string

const (
	KindCharge    EntryKind = "charge"     // model call: token + tool fees
	KindRetry     EntryKind = "retry"      // retry surcharge
	KindCacheHit  EntryKind = "cache_hit"  // cache hit, booked separately
	KindToolFee   EntryKind = "tool_fee"   // standalone tool fee
	KindLateUsage EntryKind = "late_usage" // usage reported after settlement cut
	KindReversal  EntryKind = "reversal"   // 冲正, negative offset of an entry
)

// Money is stored in micro-USD (1e-6 USD) to avoid floating point drift.
type Money int64

// ToolFee describes a single billed tool invocation.
type ToolFee struct {
	Name         string `json:"name"`
	AmountMicros Money  `json:"amount_micros"`
}

// Entry is one reconcilable ledger line.
type Entry struct {
	ID               string    `json:"id"`
	IdempotencyKey   string    `json:"idempotency_key"`
	RequestID        string    `json:"request_id"`
	Kind             EntryKind `json:"kind"`
	Model            string    `json:"model,omitempty"`
	PromptTokens     int64     `json:"prompt_tokens,omitempty"`
	CompletionTokens int64     `json:"completion_tokens,omitempty"`
	CachedTokens     int64     `json:"cached_tokens,omitempty"`
	ToolFees         []ToolFee `json:"tool_fees,omitempty"`
	RetryOf          string    `json:"retry_of,omitempty"`
	ReversalOf       string    `json:"reversal_of,omitempty"`
	Reason           string    `json:"reason,omitempty"`
	AmountMicros     Money     `json:"amount_micros"`
	CreatedAt        time.Time `json:"created_at"`
	BillingDate      string    `json:"billing_date"` // YYYY-MM-DD
}

// ChargeRequest is the payload for POST /api/billing/charge.
type ChargeRequest struct {
	IdempotencyKey   string    `json:"idempotency_key"`
	RequestID        string    `json:"request_id"`
	Model            string    `json:"model"`
	PromptTokens     int64     `json:"prompt_tokens"`
	CompletionTokens int64     `json:"completion_tokens"`
	CachedTokens     int64     `json:"cached_tokens"`
	CacheHit         bool      `json:"cache_hit"`
	Retries          int       `json:"retries"`
	ToolFees         []ToolFee `json:"tool_fees"`
	BillingDate      string    `json:"billing_date,omitempty"`
}

// ReverseRequest is the payload for POST /api/billing/reverse.
type ReverseRequest struct {
	IdempotencyKey string `json:"idempotency_key"`
	TargetKey      string `json:"target_key"` // idempotency key of the entry to reverse
	Reason         string `json:"reason"`
}

// LateUsageRequest is the payload for POST /api/billing/late-usage.
type LateUsageRequest struct {
	IdempotencyKey   string `json:"idempotency_key"`
	RequestID        string `json:"request_id"`
	Model            string `json:"model"`
	PromptTokens     int64  `json:"prompt_tokens"`
	CompletionTokens int64  `json:"completion_tokens"`
	ReportedAt       string `json:"reported_at,omitempty"`
	BillingDate      string `json:"billing_date,omitempty"`
}
