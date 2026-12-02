package budget

import (
	"errors"
	"sync"

	"capacityq/internal/model"
)

var ErrUnknownTenant = errors.New("unknown tenant")

// Manager owns the hard global budget and one per-tenant budget derived
// from the tenant plan. No request can run without holding both tokens,
// therefore even a critical-priority task cannot exceed the total budget.
type Manager struct {
	mu      sync.RWMutex
	global  *Semaphore
	tenants map[string]*model.Tenant
	plans   map[string]model.Plan
	tenant  map[string]*Semaphore
}

func NewManager(globalCapacity int, plans map[string]model.Plan, tenants []model.Tenant) *Manager {
	m := &Manager{
		global:  NewSemaphore(globalCapacity),
		tenants: make(map[string]*model.Tenant),
		plans:   plans,
		tenant:  make(map[string]*Semaphore),
	}
	for i := range tenants {
		t := tenants[i]
		m.tenants[t.ID] = &t
		if p, ok := plans[t.Plan]; ok {
			m.tenant[t.ID] = NewSemaphore(p.MaxConcurrent)
		} else {
			m.tenant[t.ID] = NewSemaphore(1)
		}
	}
	return m
}

func (m *Manager) Tenant(id string) (model.Tenant, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	t, ok := m.tenants[id]
	if !ok {
		return model.Tenant{}, false
	}
	return *t, true
}

func (m *Manager) Tenants() []model.Tenant {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]model.Tenant, 0, len(m.tenants))
	for _, t := range m.tenants {
		out = append(out, *t)
	}
	return out
}

func (m *Manager) Plan(name string) (model.Plan, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.plans[name]
	return p, ok
}

// Acquired reports whether both tokens were held; callers use the return
// value to distinguish "run now" from "join the queue".
func (m *Manager) TryAcquireOK(tenantID string) (bool, error) {
	m.mu.RLock()
	sem, ok := m.tenant[tenantID]
	m.mu.RUnlock()
	if !ok {
		return false, ErrUnknownTenant
	}
	if !m.global.TryAcquire() {
		return false, nil
	}
	if !sem.TryAcquire() {
		m.global.Release()
		return false, nil
	}
	return true, nil
}

func (m *Manager) Release(tenantID string) {
	m.mu.RLock()
	sem, ok := m.tenant[tenantID]
	m.mu.RUnlock()
	if ok {
		sem.Release()
	}
	m.global.Release()
}

func (m *Manager) Global() (capacity, inUse, available int) {
	return m.global.Capacity(), m.global.InUse(), m.global.Available()
}

func (m *Manager) TenantBudget(tenantID string) (capacity, inUse, available int, ok bool) {
	m.mu.RLock()
	sem, exists := m.tenant[tenantID]
	m.mu.RUnlock()
	if !exists {
		return 0, 0, 0, false
	}
	return sem.Capacity(), sem.InUse(), sem.Available(), true
}
