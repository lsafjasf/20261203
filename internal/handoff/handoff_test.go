package handoff

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLeaseExcludesSecondWriter(t *testing.T) {
	s := newTestStore(t)
	h := s.Create("goal", nil, nil, nil, "hash", "planner")
	if _, err := s.AcquireLease(h.ID, "agent-a", time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AcquireLease(h.ID, "agent-b", time.Minute); !errors.Is(err, ErrLeaseHeld) {
		t.Fatalf("want ErrLeaseHeld, got %v", err)
	}
}

func TestCheckpointRequiresLeaseAndPlanHash(t *testing.T) {
	s := newTestStore(t)
	h := s.Create("goal", nil, nil, nil, "hash-1", "planner")
	if _, err := s.SaveCheckpoint(h.ID, "bad-token", "hash-1", "planner", "note"); !errors.Is(err, ErrLeaseInvalid) {
		t.Fatalf("want ErrLeaseInvalid, got %v", err)
	}
	lease, err := s.AcquireLease(h.ID, "planner", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveCheckpoint(h.ID, lease.Token, "wrong-hash", "planner", "note"); !errors.Is(err, ErrPlanHash) {
		t.Fatalf("want ErrPlanHash, got %v", err)
	}
	if _, err := s.SaveCheckpoint(h.ID, lease.Token, "hash-1", "planner", "note"); err != nil {
		t.Fatal(err)
	}
}

func TestExecutorFallsBackOnIncompatibleSchema(t *testing.T) {
	good, _ := json.Marshal(Handoff{SchemaVersion: SchemaVersion, ID: "x", Goal: "g", Owner: "o", Status: "open"})
	res, err := Execute(good)
	if err != nil || res.Outcome != "executed" {
		t.Fatalf("want executed, got %+v err=%v", res, err)
	}
	bad := json.RawMessage(`{"schemaVersion":"handoff/v99","id":"x"}`)
	res, err = Execute(bad)
	if err != nil || res.Outcome != "fallback" {
		t.Fatalf("want fallback, got %+v err=%v", res, err)
	}
	missing := json.RawMessage(`{"schemaVersion":"handoff/v1","id":"x"}`)
	res, err = Execute(missing)
	if err != nil || res.Outcome != "fallback" {
		t.Fatalf("want fallback on missing fields, got %+v err=%v", res, err)
	}
}

func TestReviewVersionsArePreserved(t *testing.T) {
	s := newTestStore(t)
	h := s.Create("goal", nil, nil, nil, "", "planner")
	if _, err := s.AppendReview(h.ID, "rev", "第一版"); err != nil {
		t.Fatal(err)
	}
	log, err := s.AppendReview(h.ID, "rev", "第二版")
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Versions) != 2 || log.Versions[0].Body != "第一版" || log.Versions[1].Version != 2 {
		t.Fatalf("versions not preserved: %+v", log.Versions)
	}
	again, err := s.Reviews(h.ID)
	if err != nil || len(again.Versions) != 2 {
		t.Fatalf("reload failed: %+v err=%v", again, err)
	}
}
