package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"rulecraft/internal/rules"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	return store, dir
}

func TestSeedAndReload(t *testing.T) {
	store, dir := newTestStore(t)
	if got := len(store.Rules()); got != 5 {
		t.Fatalf("seed rules = %d, want 5", got)
	}
	if got := len(store.Versions("")); got != 4 {
		t.Fatalf("seed versions = %d, want 4", got)
	}
	reloaded, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen error = %v", err)
	}
	if got := len(reloaded.Rules()); got != 5 {
		t.Fatalf("reloaded rules = %d, want 5", got)
	}
}

func TestEnableRetainsVersionsAndStagedPreservesVersion(t *testing.T) {
	store, _ := newTestStore(t)
	candidate := rules.Rule{
		ID: "test-new", Name: "测试规则", Description: "测试",
		Priority: 60,
		Trigger: rules.Trigger{Event: "order.created", Conditions: []rules.Condition{
			{Field: "amount", Label: "订单金额", Operator: "gt", Value: "2000", Unit: "元"},
		}},
		Action: rules.Action{Type: "notify", Target: "客服主管"},
	}
	first, err := store.SaveRule(candidate, true)
	if err != nil {
		t.Fatalf("first enable error = %v", err)
	}
	if first.Version != 1 || first.Status != rules.StatusEnabled {
		t.Fatalf("first saved = %#v, want v1 enabled", first)
	}
	candidate.Name = "测试规则 v2"
	second, err := store.SaveRule(candidate, true)
	if err != nil {
		t.Fatalf("second enable error = %v", err)
	}
	if second.Version != 2 {
		t.Fatalf("second version = %d, want 2", second.Version)
	}
	candidate.Name = "暂存中的测试规则"
	candidate.Status = rules.StatusStaged
	staged, err := store.SaveRule(candidate, false)
	if err != nil {
		t.Fatalf("stage error = %v", err)
	}
	if staged.Version != 2 || staged.Status != rules.StatusStaged {
		t.Fatalf("staged = %#v, want preserved v2 staged", staged)
	}
	versions := store.Versions("test-new")
	if len(versions) != 2 {
		t.Fatalf("versions = %d, want 2", len(versions))
	}
	if versions[1].Rule.Name != "测试规则 v2" {
		t.Fatalf("latest snapshot name = %q, want v2 content", versions[1].Rule.Name)
	}
}

func TestConcurrentHitArchiveIsValidJSON(t *testing.T) {
	store, dir := newTestStore(t)
	const count = 80
	var wait sync.WaitGroup
	errors := make(chan error, count)
	for index := 0; index < count; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			errors <- store.AddHits([]rules.HitRecord{{
				ID: rules.NewID("hit"), At: rules.Now(),
				RuleID: "concurrent", EventID: "EVT-" + string(rune('A'+index%26)),
				MatchedRuleIDs: []string{"rule-a", "rule-b"}, WinningRuleID: "rule-a",
			}})
		}(index)
	}
	wait.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatalf("AddHits error = %v", err)
		}
	}
	if got := len(store.Hits(0)); got != count {
		t.Fatalf("in-memory hits = %d, want %d", got, count)
	}
	data, err := os.ReadFile(filepath.Join(dir, "hits.json"))
	if err != nil {
		t.Fatalf("read hits.json: %v", err)
	}
	var archived []rules.HitRecord
	if err := json.Unmarshal(data, &archived); err != nil {
		t.Fatalf("hits.json is invalid after concurrency: %v", err)
	}
	if len(archived) != count {
		t.Fatalf("archived hits = %d, want %d", len(archived), count)
	}
	for _, record := range archived {
		if record.RuleID != "concurrent" {
			t.Fatalf("record = %#v, want concurrent rule", record)
		}
	}
}
