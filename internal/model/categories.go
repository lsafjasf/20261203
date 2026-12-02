package model

// Final category. Every request resolves to exactly one of these values.
const (
	// CategoryOK means the upstream returned a structurally valid response
	// whose request version matched the request that was sent.
	CategoryOK = "ok"

	// CategoryParameter covers client-side argument problems (HTTP 400/422):
	// malformed JSON, missing fields, invalid enum values.
	CategoryParameter = "parameter"

	// CategoryRateLimit covers quota/throttling problems (HTTP 429, 503 with a
	// Retry-After style throttle marker).
	CategoryRateLimit = "rate_limit"

	// CategoryTimeout covers deadline problems: client context deadlines and
	// upstream HTTP 504 responses.
	CategoryTimeout = "timeout"

	// CategorySecurity covers authentication/authorization/TLS problems
	// (HTTP 401/403 and transport-level TLS failures).
	CategorySecurity = "security"

	// CategoryUpstream covers upstream availability problems (HTTP 500/502/503).
	CategoryUpstream = "upstream"

	// CategoryStructure covers responses whose transport succeeded but whose
	// body cannot be parsed or fails schema/version binding checks.
	CategoryStructure = "structure"

	// CategoryUnknown is the sink for anything that cannot be matched with
	// confidence. It is never retried automatically.
	CategoryUnknown = "unknown"
)

// Retry safety, bound by the service to the final category.
const (
	RetrySafe   = "retry_safe"
	RetryUnsafe = "retry_unsafe"
)

// Disposition is what the gateway ultimately did with the request.
const (
	DispositionSucceeded    = "succeeded"
	DispositionRetriedOK    = "retried_then_succeeded"
	DispositionStopped      = "stopped"
	DispositionManual       = "manual"
	DispositionRetriesSpent = "retries_exhausted"
)

// ManualReason explains why a request landed in the manual queue.
const (
	ManualReasonUnknown   = "unknown_category"
	ManualReasonUnsafe    = "retry_unsafe"
	ManualReasonExhausted = "retries_exhausted"
)

// Categories is the canonical, ordered list of final categories.
var Categories = []string{
	CategoryOK,
	CategoryParameter,
	CategoryRateLimit,
	CategoryTimeout,
	CategorySecurity,
	CategoryUpstream,
	CategoryStructure,
	CategoryUnknown,
}

// RetrySafety is the single binding from a final category to its retry safety.
// The gateway must never derive retry behavior anywhere else.
var RetrySafety = map[string]string{
	CategoryOK:        RetrySafe,
	CategoryParameter: RetryUnsafe,
	CategoryRateLimit: RetrySafe,
	CategoryTimeout:   RetrySafe,
	CategorySecurity:  RetryUnsafe,
	CategoryUpstream:  RetrySafe,
	CategoryStructure: RetryUnsafe,
	CategoryUnknown:   RetryUnsafe,
}

// CategoryTitles are human-readable labels used by the native HTML console.
var CategoryTitles = map[string]string{
	CategoryOK:        "成功",
	CategoryParameter: "参数错误",
	CategoryRateLimit: "限流",
	CategoryTimeout:   "超时",
	CategorySecurity:  "安全",
	CategoryUpstream:  "上游错误",
	CategoryStructure: "结构错误",
	CategoryUnknown:   "未知",
}
