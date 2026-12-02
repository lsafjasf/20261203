package billing

import (
	"testing"
	"time"
)

func testLedger() *Ledger {
	l := NewLedger(DefaultPriceBook())
	l.RetryFeeMicros = map[string]Money{"gpt-4o-mini": 200}
	return l
}

func TestChargeIdempotent(t *testing.T) {
	l := testLedger()
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	req := ChargeRequest{IdempotencyKey: "k1", RequestID: "r1", Model: "gpt-4o-mini",
		PromptTokens: 1000, CompletionTokens: 500, Retries: 1}
	first, created, err := l.Charge(req, now)
	if err != nil || !created {
		t.Fatalf("first charge: created=%v err=%v", created, err)
	}
	if len(first) != 2 { // charge + retry booked separately
		t.Fatalf("want 2 entries, got %d", len(first))
	}
	again, created, err := l.Charge(req, now)
	if err != nil || created {
		t.Fatalf("duplicate charge must not create entries: created=%v err=%v", created, err)
	}
	if len(l.Entries("")) != 2 || len(again) != 1 {
		t.Fatalf("ledger size = %d, want 2", len(l.Entries("")))
	}
}

func TestCacheHitBookedSeparately(t *testing.T) {
	l := testLedger()
	now := time.Now()
	_, _, err := l.Charge(ChargeRequest{IdempotencyKey: "k2", RequestID: "r2",
		Model: "gpt-4o", PromptTokens: 100, CacheHit: true, CachedTokens: 1000}, now)
	if err != nil {
		t.Fatal(err)
	}
	totals := l.TotalsByKind("")
	if totals[KindCacheHit] != 1250 {
		t.Fatalf("cache hit amount = %d, want 1250", totals[KindCacheHit])
	}
}

func TestReverse(t *testing.T) {
	l := testLedger()
	now := time.Now()
	l.Charge(ChargeRequest{IdempotencyKey: "k3", RequestID: "r3", Model: "gpt-4o-mini",
		PromptTokens: 1000}, now)
	rev, created, err := l.Reverse(ReverseRequest{
		IdempotencyKey: "rev1", TargetKey: "k3", Reason: "refund"}, now)
	if err != nil || !created {
		t.Fatalf("reverse: created=%v err=%v", created, err)
	}
	if rev.AmountMicros != -150 {
		t.Fatalf("reversal amount = %d, want -150", rev.AmountMicros)
	}
	if _, _, err := l.Reverse(ReverseRequest{IdempotencyKey: "rev2", TargetKey: "k3"}, now); err != ErrAlreadyReversed {
		t.Fatalf("double reverse err = %v, want ErrAlreadyReversed", err)
	}
	if _, created, _ := l.Reverse(ReverseRequest{IdempotencyKey: "rev1", TargetKey: "k3"}, now); created {
		t.Fatal("replayed reversal key must be idempotent")
	}
	if got := l.ByRequest("")["r3"]; got != 0 {
		t.Fatalf("net for r3 = %d, want 0", got)
	}
}

func TestReconcileLocatesAnomaly(t *testing.T) {
	l := testLedger()
	now := time.Now()
	date := now.Format("2006-01-02")
	l.Charge(ChargeRequest{IdempotencyKey: "k4", RequestID: "r4", Model: "gpt-4o-mini",
		PromptTokens: 1000, BillingDate: date}, now)
	mock := &MockData{
		ProviderDaily: map[string]map[string]Money{date: {"r4": 100, "r5": 50}},
		Anomalies:     map[string]string{"r5": "missing locally"},
	}
	report := Reconcile(l, mock, date, now)
	if len(report.Anomalies) != 2 {
		t.Fatalf("anomalies = %d, want 2", len(report.Anomalies))
	}
	if report.DiffTotal != 0 {
		t.Fatalf("diff total = %d, want 0", report.DiffTotal)
	}
}
