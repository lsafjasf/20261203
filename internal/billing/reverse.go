package billing

import (
	"sort"
	"time"
)

// Reverse books a 冲正 (reversal) entry that offsets an existing entry.
// It is idempotent on its own key and refuses to reverse twice.
func (l *Ledger) Reverse(req ReverseRequest, now time.Time) (Entry, bool, error) {
	if req.IdempotencyKey == "" || req.TargetKey == "" {
		return Entry{}, false, ErrBadRequest
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if idx, ok := l.byKey[req.IdempotencyKey]; ok {
		return l.entries[idx], false, nil
	}
	idx, ok := l.byKey[req.TargetKey]
	if !ok {
		return Entry{}, false, ErrTargetMissing
	}
	if l.reversed[req.TargetKey] {
		return Entry{}, false, ErrAlreadyReversed
	}
	orig := l.entries[idx]
	rev := Entry{
		ID:             l.nextID(),
		IdempotencyKey: req.IdempotencyKey,
		RequestID:      orig.RequestID,
		Kind:           KindReversal,
		Model:          orig.Model,
		ReversalOf:     orig.ID,
		Reason:         req.Reason,
		AmountMicros:   -orig.AmountMicros,
		CreatedAt:      now,
		BillingDate:    dateOf(now),
	}
	l.reversed[req.TargetKey] = true
	return l.appendLocked(rev), true, nil
}

// BookLateUsage records usage reported after the settlement cut as its own
// entry kind; persistence to JSON is handled by the caller (Store).
func (l *Ledger) BookLateUsage(req LateUsageRequest, now time.Time) (Entry, bool, error) {
	if req.IdempotencyKey == "" || req.RequestID == "" {
		return Entry{}, false, ErrBadRequest
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if idx, ok := l.byKey[req.IdempotencyKey]; ok {
		return l.entries[idx], false, nil
	}
	date := req.BillingDate
	if date == "" {
		date = dateOf(now)
	}
	e := Entry{
		ID:               l.nextID(),
		IdempotencyKey:   req.IdempotencyKey,
		RequestID:        req.RequestID,
		Kind:             KindLateUsage,
		Model:            req.Model,
		PromptTokens:     req.PromptTokens,
		CompletionTokens: req.CompletionTokens,
		AmountMicros:     l.prices.tokenCost(req.Model, req.PromptTokens, req.CompletionTokens, 0),
		CreatedAt:        now,
		BillingDate:      date,
	}
	return l.appendLocked(e), true, nil
}

// Entries returns a copy of all entries, optionally filtered by billing date.
func (l *Ledger) Entries(date string) []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Entry, 0, len(l.entries))
	for _, e := range l.entries {
		if date == "" || e.BillingDate == date {
			out = append(out, e)
		}
	}
	return out
}

// ByRequest groups net amounts per request for anomaly location.
func (l *Ledger) ByRequest(date string) map[string]Money {
	totals := map[string]Money{}
	for _, e := range l.Entries(date) {
		totals[e.RequestID] += e.AmountMicros
	}
	return totals
}

// TotalsByKind sums net amounts per entry kind for a billing date.
func (l *Ledger) TotalsByKind(date string) map[EntryKind]Money {
	totals := map[EntryKind]Money{}
	for _, e := range l.Entries(date) {
		totals[e.Kind] += e.AmountMicros
	}
	return totals
}

// SortedEntries returns entries for a date ordered by creation time.
func (l *Ledger) SortedEntries(date string) []Entry {
	entries := l.Entries(date)
	sortEntries(entries)
	return entries
}

func sortEntries(entries []Entry) {
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].CreatedAt.Before(entries[j].CreatedAt)
	})
}
