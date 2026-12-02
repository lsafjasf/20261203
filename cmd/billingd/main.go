package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"billing/internal/billing"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataDir := flag.String("data", "data", "JSON persistence directory")
	mockDir := flag.String("mock", "mock", "local mock directory")
	webDir := flag.String("web", "web", "static web directory")
	seed := flag.Bool("seed", true, "seed demo billing data on startup")
	flag.Parse()

	mock, err := billing.LoadMock(*mockDir)
	if err != nil {
		log.Fatalf("load mock: %v", err)
	}
	ledger := billing.NewLedger(billing.DefaultPriceBook())
	ledger.RetryFeeMicros = mock.RetryFeeMicros

	store, err := billing.NewStore(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	srv := billing.NewServer(ledger, store, mock)

	// Reload persisted late usage into the ledger (idempotent by key).
	if late, err := store.LateUsage(); err != nil {
		log.Printf("reload late usage: %v", err)
	} else {
		for _, e := range late {
			_, _, _ = ledger.BookLateUsage(billing.LateUsageRequest{
				IdempotencyKey:   e.IdempotencyKey,
				RequestID:        e.RequestID,
				Model:            e.Model,
				PromptTokens:     e.PromptTokens,
				CompletionTokens: e.CompletionTokens,
				BillingDate:      e.BillingDate,
			}, e.CreatedAt)
		}
	}

	if *seed {
		seedDemo(srv, store)
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", srv.Routes())
	mux.Handle("/", http.FileServer(http.Dir(*webDir)))

	log.Printf("billingd listening on %s (data=%s mock=%s)", *addr, *dataDir, *mockDir)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

// seedDemo books a few representative calls so the reconcile page has data:
// normal calls, retries, a cache hit, a reversal and late usage.
func seedDemo(srv *billing.Server, store *billing.Store) {
	now := time.Now()
	date := now.Format("2006-01-02")
	charges := []billing.ChargeRequest{
		{IdempotencyKey: "seed-req-1001", RequestID: "req-1001", Model: "gpt-4o",
			PromptTokens: 1200, CompletionTokens: 300, BillingDate: date},
		{IdempotencyKey: "seed-req-1002", RequestID: "req-1002", Model: "gpt-4o-mini",
			PromptTokens: 4000, CompletionTokens: 800, Retries: 2, BillingDate: date},
		{IdempotencyKey: "seed-req-1003", RequestID: "req-1003", Model: "claude-sonnet",
			PromptTokens: 900, CompletionTokens: 450, CacheHit: true, CachedTokens: 600,
			ToolFees: []billing.ToolFee{{Name: "web_search", AmountMicros: 1500}}, BillingDate: date},
		{IdempotencyKey: "seed-req-1004", RequestID: "req-1004", Model: "gpt-4o",
			PromptTokens: 2000, CompletionTokens: 500, Retries: 1, BillingDate: date},
	}
	for _, c := range charges {
		if _, _, err := srv.Ledger.Charge(c, now); err != nil {
			log.Printf("seed charge %s: %v", c.RequestID, err)
		}
	}
	// 冲正: req-1004 was mis-billed, reverse it.
	if _, _, err := srv.Ledger.Reverse(billing.ReverseRequest{
		IdempotencyKey: "seed-rev-1004", TargetKey: "seed-req-1004", Reason: "mis-billed duplicate",
	}, now); err != nil {
		log.Printf("seed reverse: %v", err)
	}
	// Late usage arriving after the settlement cut, persisted to JSON.
	// BookLateUsage is idempotent, so restarts replay without duplicating.
	late, created, err := srv.Ledger.BookLateUsage(billing.LateUsageRequest{
		IdempotencyKey: "seed-late-1005", RequestID: "req-1005", Model: "gpt-4o-mini",
		PromptTokens: 1500, CompletionTokens: 200, BillingDate: date,
	}, now)
	if err != nil {
		log.Printf("seed late usage: %v", err)
	} else if created {
		if err := store.AppendLateUsage(late); err != nil {
			log.Printf("persist late usage: %v", err)
		}
	}
}
