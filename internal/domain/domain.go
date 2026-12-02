// Package domain defines the core models for the error-text management service.
//
// An error text entry is always scoped by three dimensions together:
//   - an error code (ErrorCode)
//   - a support process version (Process + ProcessVersion)
//   - a language region (Locale)
//
// Locale fallback must never cross process versions: when a translation is
// missing, only entries belonging to the same process version may be used.
package domain

import "time"

// Process describes a support process. A process is versioned; updating a
// process creates a new process version instead of mutating the old one.
type Process struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Version     int       `json:"version"`
	Description string    `json:"description,omitempty"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// ErrorCode is a catalogued error code that entries can be attached to.
type ErrorCode struct {
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

// RecoveryAction describes a user-facing remediation step. It is stored as
// part of an entry and therefore written into the JSON data files.
type RecoveryAction struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	URL         string `json:"url,omitempty"`
}

// Revision is an immutable point-in-time record of an entry. Published
// revisions are retained forever so historical copy remains traceable.
type Revision struct {
	Revision       int              `json:"revision"`
	Status         string           `json:"status"`
	Title          string           `json:"title"`
	Message        string           `json:"message"`
	UserNote       string           `json:"userNote,omitempty"`
	Recovery       []RecoveryAction `json:"recovery,omitempty"`
	SupportTicket  string           `json:"supportTicket,omitempty"`
	ManualOverride bool             `json:"manualOverride"`
	EditedBy       string           `json:"editedBy,omitempty"`
	Note           string           `json:"note,omitempty"`
	At             time.Time        `json:"at"`
}

// TextEntry is a single piece of error copy keyed by (error code, process
// version, locale). The same error code in different locales or process
// versions is represented by distinct entries.
type TextEntry struct {
	ID             string           `json:"id"`
	ErrorCode      string           `json:"errorCode"`
	ProcessID      string           `json:"processId"`
	ProcessVersion int              `json:"processVersion"`
	Locale         string           `json:"locale"`
	Status         string           `json:"status"`
	Title          string           `json:"title"`
	Message        string           `json:"message"`
	UserNote       string           `json:"userNote,omitempty"`
	Recovery       []RecoveryAction `json:"recovery,omitempty"`
	SupportTicket  string           `json:"supportTicket,omitempty"`
	// NeedsReview is set when the backing support process has been updated and
	// the copy has to be re-audited for the new process version.
	NeedsReview bool `json:"needsReview"`
	// ManualOverride marks copy changed by a human. Batch operations must skip
	// such entries instead of overwriting them.
	ManualOverride bool       `json:"manualOverride"`
	Revision       int        `json:"revision"`
	History        []Revision `json:"history,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

// Entry statuses.
const (
	StatusDraft     = "draft"
	StatusPublished = "published"
	StatusArchived  = "archived"
)

// ResolveResult is returned by locale fallback resolution.
type ResolveResult struct {
	Entry           *TextEntry `json:"entry"`
	RequestedLocale string     `json:"requestedLocale"`
	ResolvedLocale  string     `json:"resolvedLocale"`
	FallbackUsed    bool       `json:"fallbackUsed"`
}

// LocaleChain returns the fallback chain for a locale, most specific first.
// "zh-CN" -> ["zh-CN", "zh", "en"]. The chain never leaves the process
// version; version safety is enforced by the resolver itself.
func LocaleChain(locale string) []string {
	chain := []string{locale}
	if i := indexByte(locale, '-'); i > 0 {
		chain = append(chain, locale[:i])
	}
	for _, fallback := range []string{"en"} {
		if !containsString(chain, fallback) {
			chain = append(chain, fallback)
		}
	}
	return chain
}

func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

func containsString(xs []string, target string) bool {
	for _, x := range xs {
		if x == target {
			return true
		}
	}
	return false
}
