package plan_test

import (
	"testing"
	"time"

	"toolconfirm/internal/plan"
)

func testPlan(t *testing.T, tool string, params map[string]any, expiry time.Time) plan.Plan {
	t.Helper()
	scope := plan.Scope{
		Actions:   []string{"file:delete"},
		Resources: []string{"/tmp/a.txt"},
	}
	p, err := plan.New(tool, params, scope, time.Unix(1_700_000_000, 0).UTC(), time.Minute)
	if err != nil {
		t.Fatalf("plan.New: %v", err)
	}
	return p
}

func TestHashIsStableAndCanonical(t *testing.T) {
	base := map[string]any{"path": "/tmp/a.txt", "mode": "hard"}
	p1 := testPlan(t, "delete_file", base, time.Now())

	// Map iteration order is randomized; hashing must stay canonical.
	p2 := testPlan(t, "delete_file", map[string]any{"mode": "hard", "path": "/tmp/a.txt"}, time.Now())

	if p1.Hash != p2.Hash {
		t.Fatalf("hash differs for equal content: %s vs %s", p1.Hash, p2.Hash)
	}
	if p1.Version != p1.Hash[:12] {
		t.Fatalf("version %q not derived from hash %q", p1.Version, p1.Hash)
	}
	ok, err := p1.VerifyHash()
	if err != nil || !ok {
		t.Fatalf("VerifyHash = %v, %v; want true", ok, err)
	}
}

func TestHashChangesWhenContentChanges(t *testing.T) {
	reference := testPlan(t, "delete_file", map[string]any{"path": "/tmp/a.txt"}, time.Now())

	cases := []struct {
		name   string
		tool   string
		params map[string]any
	}{
		{"param changed", "delete_file", map[string]any{"path": "/tmp/b.txt"}},
		{"tool changed", "write_file", map[string]any{"path": "/tmp/a.txt"}},
		{"param added", "delete_file", map[string]any{"path": "/tmp/a.txt", "force": true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			other := testPlan(t, tc.tool, tc.params, time.Now())
			if other.Hash == reference.Hash {
				t.Fatalf("hash unchanged after %s", tc.name)
			}
		})
	}
}

func TestExpiry(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	scope := plan.Scope{Actions: []string{"x:run"}, Resources: []string{"r"}}
	p, err := plan.New("tool", map[string]any{"k": "v"}, scope, now, 2*time.Minute)
	if err != nil {
		t.Fatalf("plan.New: %v", err)
	}
	if p.Expired(now.Add(time.Minute)) {
		t.Fatal("plan should not be expired before ExpiresAt")
	}
	if !p.Expired(now.Add(2 * time.Minute)) {
		t.Fatal("plan should be expired at/after ExpiresAt")
	}
}

func TestNewRejectsInvalidInput(t *testing.T) {
	scope := plan.Scope{Actions: []string{"x"}}
	if _, err := plan.New("", nil, scope, time.Now(), time.Minute); err == nil {
		t.Fatal("expected error for empty tool")
	}
	if _, err := plan.New("tool", nil, scope, time.Now(), 0); err == nil {
		t.Fatal("expected error for non-positive ttl")
	}
}
