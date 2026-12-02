package budget

import (
	"errors"
	"testing"

	"capacityq/internal/model"
)

func testSetup() *Manager {
	plans := map[string]model.Plan{
		"basic":   {Name: "basic", MaxConcurrent: 2},
		"premium": {Name: "premium", MaxConcurrent: 3},
	}
	tenants := []model.Tenant{
		{ID: "a", Plan: "basic"},
		{ID: "b", Plan: "premium"},
	}
	return NewManager(3, plans, tenants)
}

func TestSemaphoreHardLimit(t *testing.T) {
	sem := NewSemaphore(2)
	if !sem.TryAcquire() || !sem.TryAcquire() {
		t.Fatal("first two acquires should succeed")
	}
	if sem.TryAcquire() {
		t.Fatal("third acquire must be rejected at the hard limit")
	}
	sem.Release()
	if !sem.TryAcquire() {
		t.Fatal("acquire after release should succeed")
	}
	if sem.InUse() != 2 || sem.Available() != 0 {
		t.Fatalf("unexpected counts: inUse=%d available=%d", sem.InUse(), sem.Available())
	}
}

func TestManagerGlobalAndTenantBudgets(t *testing.T) {
	m := testSetup()

	ok, err := m.TryAcquireOK("a")
	if err != nil || !ok {
		t.Fatalf("first tenant-a acquire: ok=%v err=%v", ok, err)
	}
	if ok, _ := m.TryAcquireOK("a"); !ok {
		t.Fatal("second tenant-a slot should be available (plan cap 2)")
	}
	if ok, _ := m.TryAcquireOK("a"); ok {
		t.Fatal("third tenant-a slot must exceed plan budget")
	}

	if ok, _ := m.TryAcquireOK("b"); !ok {
		t.Fatal("tenant-b should take the last global slot")
	}
	if ok, _ := m.TryAcquireOK("b"); ok {
		t.Fatal("global budget is exhausted; even another tenant must wait")
	}

	cap, inUse, available := m.Global()
	if cap != 3 || inUse != 3 || available != 0 {
		t.Fatalf("global state = %d/%d available=%d", inUse, cap, available)
	}

	m.Release("a")
	if ok, _ := m.TryAcquireOK("b"); !ok {
		t.Fatal("freed global slot should allow tenant-b to proceed")
	}
}

func TestManagerUnknownTenant(t *testing.T) {
	m := testSetup()
	if _, err := m.TryAcquireOK("ghost"); !errors.Is(err, ErrUnknownTenant) {
		t.Fatalf("expected ErrUnknownTenant, got %v", err)
	}
}

func TestReleaseWithoutAcquireIsSafe(t *testing.T) {
	m := testSetup()
	m.Release("a") // must not block or panic on empty semaphore
	m.Release("ghost")
}
