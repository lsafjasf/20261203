package router

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestEngine(t *testing.T) (*Engine, *Store) {
	t.Helper()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	return NewEngine(store), store
}

func TestRouteBuildsExplainedChain(t *testing.T) {
	engine, store := newTestEngine(t)
	decision, err := engine.Route(RouteRequest{
		TaskType:      "code",
		ContextTokens: 32000,
		CostCap:       0.20,
	})
	if err != nil {
		t.Fatalf("Route() error = %v", err)
	}
	if decision.Status != "routed" {
		t.Fatalf("status = %q, want routed", decision.Status)
	}
	if decision.Primary != "nimbus-pro" {
		t.Fatalf("primary = %q, want quality-first nimbus-pro", decision.Primary)
	}
	if len(decision.FallbackChain) == 0 {
		t.Fatal("fallback chain is empty")
	}
	if len(decision.Reasons) < 4 {
		t.Fatalf("reasons = %d, want at least 4", len(decision.Reasons))
	}
	for _, reason := range decision.Reasons {
		if !strings.Contains(reason, "权重") && !strings.Contains(reason, "健康") &&
			!strings.Contains(reason, "成本") && !strings.Contains(reason, "得分") &&
			!strings.Contains(reason, "降级") {
			t.Fatalf("reason has no routing explanation: %q", reason)
		}
	}
	primary := decision.Candidates[0]
	if primary.QualityScore == 0 || primary.CostScore == 0 || primary.LatencyScore == 0 || primary.HealthScore == 0 {
		t.Fatalf("factor scores incomplete: %+v", primary)
	}
	if len(store.Decisions()) != 1 {
		t.Fatalf("history count = %d, want 1", len(store.Decisions()))
	}
}

func TestSimulatedFailureFallsBackAndPersists(t *testing.T) {
	engine, store := newTestEngine(t)
	decision, err := engine.Route(RouteRequest{
		TaskType:        "reasoning",
		ContextTokens:   24000,
		CostCap:         0.20,
		SimulateFailure: true,
	})
	if err != nil {
		t.Fatalf("Route() error = %v", err)
	}
	if !decision.FallbackUsed {
		t.Fatal("FallbackUsed = false, want true")
	}
	if len(decision.Attempts) < 2 {
		t.Fatalf("attempts = %d, want at least 2", len(decision.Attempts))
	}
	if decision.Attempts[0].Status != "failed" {
		t.Fatalf("first attempt status = %q, want failed", decision.Attempts[0].Status)
	}
	if decision.Attempts[1].Status != "success" {
		t.Fatalf("second attempt status = %q, want success", decision.Attempts[1].Status)
	}
	if decision.Selected != decision.FallbackChain[0] {
		t.Fatalf("selected = %q, want first fallback %q", decision.Selected, decision.FallbackChain[0])
	}
	if !strings.Contains(decision.Attempts[1].Response, "本地 Mock") {
		t.Fatalf("response is not from local mock: %q", decision.Attempts[1].Response)
	}

	historyPath := filepath.Join(store.dir, "history.json")
	raw, err := os.ReadFile(historyPath)
	if err != nil {
		t.Fatalf("read history.json: %v", err)
	}
	var file HistoryFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("decode history.json: %v", err)
	}
	if len(file.Decisions) != 1 || len(file.Decisions[0].FallbackChain) == 0 {
		t.Fatalf("fallback chain not persisted: %+v", file.Decisions)
	}
}

func TestVersionSwitchKeepsSearchableHistoryAndComparesChains(t *testing.T) {
	engine, store := newTestEngine(t)
	baseline, err := engine.Route(RouteRequest{TaskType: "code", ContextTokens: 32000, CostCap: 0.20})
	if err != nil {
		t.Fatalf("baseline Route() error = %v", err)
	}
	if _, err := store.SetActivePolicy("v3"); err != nil {
		t.Fatalf("SetActivePolicy(v3) error = %v", err)
	}
	changed, err := engine.Route(RouteRequest{TaskType: "code", ContextTokens: 32000, CostCap: 0.20})
	if err != nil {
		t.Fatalf("changed Route() error = %v", err)
	}
	if changed.PolicyVersion != "v3" {
		t.Fatalf("policy version = %q, want v3", changed.PolicyVersion)
	}
	if changed.Primary == baseline.Primary && sameStrings(changed.FallbackChain, baseline.FallbackChain) {
		t.Fatal("routing decision did not change between quality-first and cost-first policies")
	}

	history := store.SearchDecisions(DecisionFilter{Query: "code", Limit: 20})
	if len(history) != 2 {
		t.Fatalf("search across versions returned %d decisions, want 2", len(history))
	}
	filtered := store.SearchDecisions(DecisionFilter{Version: "v2", Limit: 20})
	if len(filtered) != 1 || filtered[0].ID != baseline.ID {
		t.Fatalf("version filter returned %+v", filtered)
	}

	comparison := CompareDecisions(baseline, changed)
	if !comparison.PrimaryChanged && !comparison.ChainChanged {
		t.Fatal("comparison did not detect a route change")
	}
	if comparison.AddedModels == nil || comparison.RemovedModels == nil {
		t.Fatal("comparison lists should be non-nil for JSON")
	}
}

func TestUnroutableRequestIsRecorded(t *testing.T) {
	engine, store := newTestEngine(t)
	decision, err := engine.Route(RouteRequest{TaskType: "chat", ContextTokens: 128000, CostCap: 0.0001})
	if err != nil {
		t.Fatalf("Route() error = %v", err)
	}
	if decision.Status != "unroutable" {
		t.Fatalf("status = %q, want unroutable", decision.Status)
	}
	if len(decision.FallbackChain) != 0 {
		t.Fatalf("fallback chain = %v, want empty", decision.FallbackChain)
	}
	if len(store.Decisions()) != 1 {
		t.Fatalf("unroutable request was not saved")
	}
}

func TestStoreReloadsActivePolicyAndHistory(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	if _, err := store.SetActivePolicy("v3"); err != nil {
		t.Fatalf("SetActivePolicy(v3) error = %v", err)
	}
	decision, err := NewEngine(store).Route(RouteRequest{TaskType: "chat", ContextTokens: 8000, CostCap: 0.20})
	if err != nil {
		t.Fatalf("Route() error = %v", err)
	}

	reloaded, err := NewStore(dir)
	if err != nil {
		t.Fatalf("reload NewStore() error = %v", err)
	}
	if reloaded.ActivePolicy().ID != "v3" {
		t.Fatalf("reloaded active policy = %q, want v3", reloaded.ActivePolicy().ID)
	}
	if got := reloaded.Decisions(); len(got) != 1 || got[0].ID != decision.ID {
		t.Fatalf("reloaded history = %+v", got)
	}
}
