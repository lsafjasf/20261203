package billing

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	ErrDuplicateKey    = errors.New("idempotency key already recorded")
	ErrTargetMissing   = errors.New("reversal target not found")
	ErrAlreadyReversed = errors.New("entry already reversed")
	ErrBadRequest      = errors.New("invalid request")
)

// PriceBook holds per-model token prices in micro-USD per 1K tokens.
type PriceBook struct {
	PromptPer1K     map[string]Money
	CompletionPer1K map[string]Money
	CachedPer1K     map[string]Money
}

func DefaultPriceBook() *PriceBook {
	return &PriceBook{
		PromptPer1K:     map[string]Money{"gpt-4o": 2500, "gpt-4o-mini": 150, "claude-sonnet": 3000},
		CompletionPer1K: map[string]Money{"gpt-4o": 10000, "gpt-4o-mini": 600, "claude-sonnet": 15000},
		CachedPer1K:     map[string]Money{"gpt-4o": 1250, "gpt-4o-mini": 75, "claude-sonnet": 300},
	}
}

func (p *PriceBook) tokenCost(model string, prompt, completion, cached int64) Money {
	per := func(table map[string]Money, tokens int64) Money {
		rate, ok := table[model]
		if !ok {
			rate = table["gpt-4o-mini"]
		}
		return Money(tokens) * rate / 1000
	}
	return per(p.PromptPer1K, prompt) + per(p.CompletionPer1K, completion) + per(p.CachedPer1K, cached)
}

// Ledger is an in-memory, idempotent ledger of reconcilable entries.
type Ledger struct {
	mu       sync.Mutex
	entries  []Entry
	byKey    map[string]int // idempotency key -> index
	reversed map[string]bool
	seq      int
	prices   *PriceBook
	// RetryFeeMicros is loaded from the local mock (per model, per retry).
	RetryFeeMicros map[string]Money
}

func NewLedger(prices *PriceBook) *Ledger {
	return &Ledger{
		byKey:          make(map[string]int),
		reversed:       make(map[string]bool),
		prices:         prices,
		RetryFeeMicros: map[string]Money{},
	}
}

func (l *Ledger) nextID() string {
	l.seq++
	return fmt.Sprintf("le-%06d", l.seq)
}

func dateOf(t time.Time) string { return t.Format("2006-01-02") }

// Charge books a model call. Retry surcharges and cache hits are booked as
// separate entries. The call is idempotent on IdempotencyKey.
func (l *Ledger) Charge(req ChargeRequest, now time.Time) ([]Entry, bool, error) {
	if req.IdempotencyKey == "" || req.RequestID == "" {
		return nil, false, ErrBadRequest
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if idx, ok := l.byKey[req.IdempotencyKey]; ok {
		return []Entry{l.entries[idx]}, false, nil // duplicate delivery, no double billing
	}
	date := req.BillingDate
	if date == "" {
		date = dateOf(now)
	}
	var toolSum Money
	for _, tf := range req.ToolFees {
		toolSum += tf.AmountMicros
	}
	base := Entry{
		ID:               l.nextID(),
		IdempotencyKey:   req.IdempotencyKey,
		RequestID:        req.RequestID,
		Kind:             KindCharge,
		Model:            req.Model,
		PromptTokens:     req.PromptTokens,
		CompletionTokens: req.CompletionTokens,
		ToolFees:         req.ToolFees,
		AmountMicros:     l.prices.tokenCost(req.Model, req.PromptTokens, req.CompletionTokens, 0) + toolSum,
		CreatedAt:        now,
		BillingDate:      date,
	}
	created := []Entry{l.appendLocked(base)}
	if req.CacheHit && req.CachedTokens > 0 {
		hit := base
		hit.ID = l.nextID()
		hit.IdempotencyKey = req.IdempotencyKey + ":cache"
		hit.Kind = KindCacheHit
		hit.PromptTokens, hit.CompletionTokens, hit.ToolFees = 0, 0, nil
		hit.CachedTokens = req.CachedTokens
		hit.AmountMicros = l.prices.tokenCost(req.Model, 0, 0, req.CachedTokens)
		created = append(created, l.appendLocked(hit))
	}
	for i := 1; i <= req.Retries; i++ {
		fee := l.RetryFeeMicros[req.Model]
		retry := Entry{
			ID:             l.nextID(),
			IdempotencyKey: fmt.Sprintf("%s:retry:%d", req.IdempotencyKey, i),
			RequestID:      req.RequestID,
			Kind:           KindRetry,
			Model:          req.Model,
			RetryOf:        base.ID,
			AmountMicros:   fee,
			CreatedAt:      now,
			BillingDate:    date,
		}
		created = append(created, l.appendLocked(retry))
	}
	return created, true, nil
}

func (l *Ledger) appendLocked(e Entry) Entry {
	l.entries = append(l.entries, e)
	l.byKey[e.IdempotencyKey] = len(l.entries) - 1
	return e
}
