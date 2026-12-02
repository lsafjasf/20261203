package gateway

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"modelgateway/internal/mockupstream"
	"modelgateway/internal/model"
	"modelgateway/internal/scenarios"
)

func newTestEngine(t *testing.T) (*Engine, *Store, *httptest.Server) {
	t.Helper()
	upstream := httptest.NewServer(mockupstream.New().Handler())
	t.Cleanup(upstream.Close)

	store, err := NewStore(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	client := NewClient(ClientConfig{
		BaseURL:        upstream.URL,
		AttemptTimeout: 2 * time.Second,
	})
	cfg := Config{
		MaxAttempts:    4,
		BaseBackoff:    time.Millisecond,
		MaxBackoff:     5 * time.Millisecond,
		AttemptTimeout: 2 * time.Second,
		OverallTimeout: 10 * time.Second,
	}
	return NewEngine(client, store, cfg), store, upstream
}

func runRequest(t *testing.T, engine *Engine, scenario string) *model.Record {
	t.Helper()
	req := model.Request{
		ID:       "req-" + scenario,
		Version:  "v1",
		Scenario: scenario,
	}
	record, err := engine.Execute(context.Background(), req)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	return record
}

func TestOKSingleAttempt(t *testing.T) {
	engine, _, _ := newTestEngine(t)
	record := runRequest(t, engine, scenarios.OK)

	if record.FinalCategory != model.CategoryOK {
		t.Fatalf("category = %s", record.FinalCategory)
	}
	if len(record.Attempts) != 1 {
		t.Fatalf("attempts = %d, want 1", len(record.Attempts))
	}
	if record.Disposition != model.DispositionSucceeded || record.NeedsManual {
		t.Fatalf("unexpected disposition %+v", record)
	}
	if record.FinalResponse == nil || record.FinalResponse.Version != "v1" {
		t.Fatal("final response must be the version-bound envelope")
	}
}

func TestUnsafeCategoryStopsImmediatelyAndEnqueuesManual(t *testing.T) {
	unsafeScenarios := []string{
		scenarios.Parameter,
		scenarios.Security,
		scenarios.Structure,
		scenarios.StaleVersion,
		scenarios.Unknown,
		scenarios.TLSError,
	}
	for _, scenario := range unsafeScenarios {
		t.Run(scenario, func(t *testing.T) {
			engine, store, _ := newTestEngine(t)
			record := runRequest(t, engine, scenario)

			if len(record.Attempts) != 1 {
				t.Fatalf("%s: attempts = %d, unsafe categories must not retry",
					scenario, len(record.Attempts))
			}
			if record.RetrySafety != model.RetryUnsafe || !record.NeedsManual {
				t.Fatalf("%s: must be unsafe and manual, got %+v", scenario, record)
			}
			if record.FinalResponse != nil {
				t.Fatalf("%s: failed response must never become final", scenario)
			}
			items, err := store.ListManual()
			if err != nil || len(items) != 1 || items[0].RequestID != record.Request.ID {
				t.Fatalf("%s: manual queue = %+v err=%v", scenario, items, err)
			}
		})
	}
}

func TestRateLimitRetriesAndPersistsChain(t *testing.T) {
	engine, store, _ := newTestEngine(t)
	record := runRequest(t, engine, scenarios.RateLimit)

	// Rate limit is retry safe but the mock returns 429 every time, so the
	// budget is exhausted and the request goes manual.
	if record.FinalCategory != model.CategoryRateLimit {
		t.Fatalf("category = %s", record.FinalCategory)
	}
	if len(record.Attempts) != 4 {
		t.Fatalf("attempts = %d, want all 4", len(record.Attempts))
	}
	if record.Disposition != model.DispositionManual || record.ManualReason != model.ManualReasonExhausted {
		t.Fatalf("disposition = %s reason = %s", record.Disposition, record.ManualReason)
	}
	for _, attempt := range record.Attempts {
		if attempt.Classification.RetryAfter == "" {
			t.Fatal("rate limit attempts must record Retry-After evidence")
		}
	}

	persisted, err := store.ReadRecord(record.Request.ID)
	if err != nil {
		t.Fatalf("read record: %v", err)
	}
	if persisted.FinalCategory != record.FinalCategory ||
		len(persisted.DegradationChain) != 4 {
		t.Fatalf("persisted record mismatch: %+v", persisted)
	}
}

func TestRecoverySucceedsWithoutMixingStaleResponses(t *testing.T) {
	engine, _, _ := newTestEngine(t)
	record := runRequest(t, engine, scenarios.Recover)

	if record.FinalCategory != model.CategoryOK {
		t.Fatalf("category = %s, want ok after recovery", record.FinalCategory)
	}
	if len(record.Attempts) != 3 {
		t.Fatalf("attempts = %d, want 3", len(record.Attempts))
	}
	if record.Disposition != model.DispositionRetriedOK || record.NeedsManual {
		t.Fatalf("disposition = %s manual=%v", record.Disposition, record.NeedsManual)
	}
	if record.OriginalError == nil {
		t.Fatal("original first failure must be preserved")
	}
	if record.OriginalError.Classification.Category != model.CategoryUpstream {
		t.Fatalf("original error category = %s", record.OriginalError.Classification.Category)
	}

	// Only the final recovered envelope may appear as the response; the two
	// failed attempts have no envelope attached to the record's final response.
	if record.FinalResponse == nil || record.FinalResponse.RequestID != record.Request.ID {
		t.Fatal("final response must belong to this request id")
	}
	if record.FinalResponse.Version != "v1" {
		t.Fatal("final response must carry the request version")
	}

	actions := map[int]string{}
	for _, link := range record.DegradationChain {
		actions[link.Seq] = link.Action
	}
	if actions[1] != "retry" || actions[2] != "retry" || actions[3] != "accept" {
		t.Fatalf("degradation chain actions = %v", actions)
	}
}

func TestStaleResponseIsMarkedDiscardedAndNeverFinal(t *testing.T) {
	engine, _, _ := newTestEngine(t)
	record := runRequest(t, engine, scenarios.StaleVersion)

	link := record.DegradationChain[0]
	if !link.DiscardedAsStale {
		t.Fatal("stale structure response must be flagged discarded in the chain")
	}
	if link.ResponseVersion != "v0.9-legacy" {
		t.Fatalf("response version = %q", link.ResponseVersion)
	}
	if record.FinalResponse != nil {
		t.Fatal("a stale response must never become the final response")
	}
}

func TestSingleFinalCategoryAcrossRetries(t *testing.T) {
	engine, _, _ := newTestEngine(t)
	record := runRequest(t, engine, scenarios.Recover)

	categoryCount := map[string]int{}
	for _, attempt := range record.Attempts {
		categoryCount[attempt.Classification.Category]++
	}
	if categoryCount[model.CategoryOK] != 1 {
		t.Fatalf("expected exactly one ok classification, got %v", categoryCount)
	}
	// Even though attempts saw upstream + ok, there is one final category.
	if record.FinalCategory != model.CategoryOK {
		t.Fatalf("final category = %s", record.FinalCategory)
	}
}

func TestOverallTimeoutShortCircuitsToManual(t *testing.T) {
	upstream := httptest.NewServer(mockupstream.New().Handler())
	t.Cleanup(upstream.Close)

	store, _ := NewStore(filepath.Join(t.TempDir(), "data"))
	client := NewClient(ClientConfig{BaseURL: upstream.URL, AttemptTimeout: time.Second})
	cfg := Config{
		MaxAttempts:    4,
		BaseBackoff:    50 * time.Millisecond,
		MaxBackoff:     50 * time.Millisecond,
		AttemptTimeout: time.Second,
		OverallTimeout: 5 * time.Millisecond,
	}
	engine := NewEngine(client, store, cfg)

	record, err := engine.Execute(context.Background(), model.Request{
		ID: "req-timeout", Version: "v1", Scenario: scenarios.RateLimit,
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if record.FinalCategory != model.CategoryTimeout || !record.NeedsManual {
		t.Fatalf("overall timeout must become manual timeout, got %+v", record)
	}
}
