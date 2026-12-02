package handoff

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	ErrNotFound       = errors.New("handoff not found")
	ErrLeaseHeld      = errors.New("lease held by another agent")
	ErrLeaseInvalid   = errors.New("missing or invalid lease token")
	ErrPlanHash       = errors.New("plan hash mismatch")
	ErrSchemaMismatch = errors.New("incompatible schema version")
)

// Store persists handoffs in memory and checkpoints/permission
// snapshots/review logs as JSON files under Dir.
type Store struct {
	Dir string

	mu       sync.Mutex
	handoffs map[string]*Handoff
	leases   map[string]*Lease
}

func NewStore(dir string) (*Store, error) {
	for _, sub := range []string{"checkpoints", "permissions", "reviews"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, err
		}
	}
	return &Store{
		Dir:      dir,
		handoffs: map[string]*Handoff{},
		leases:   map[string]*Lease{},
	}, nil
}

func newToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// writeJSON atomically persists v as indented JSON (temp file + rename).
func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) Create(goal string, constraints, evidence, pending []string, planHash, owner string) *Handoff {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	h := &Handoff{
		SchemaVersion: SchemaVersion,
		ID:            newToken()[:12],
		Goal:          goal,
		Constraints:   constraints,
		Evidence:      evidence,
		Pending:       pending,
		PlanHash:      planHash,
		Owner:         owner,
		Status:        "open",
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	s.handoffs[h.ID] = h
	return h
}

func (s *Store) Get(id string) (*Handoff, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.handoffs[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *h
	return &cp, nil
}

func (s *Store) List() []*Handoff {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Handoff, 0, len(s.handoffs))
	for _, h := range s.handoffs {
		cp := *h
		out = append(out, &cp)
	}
	return out
}

// AcquireLease grants holder exclusive write access; a live lease held by
// someone else blocks the acquisition so two agents never write together.
func (s *Store) AcquireLease(id, holder string, ttl time.Duration) (*Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.handoffs[id]; !ok {
		return nil, ErrNotFound
	}
	if cur, ok := s.leases[id]; ok && !cur.Expired(time.Now()) && cur.Holder != holder {
		return nil, fmt.Errorf("%w: %s", ErrLeaseHeld, cur.Holder)
	}
	l := &Lease{
		HandoffID: id,
		Holder:    holder,
		Token:     newToken(),
		ExpiresAt: time.Now().Add(ttl),
	}
	s.leases[id] = l
	s.handoffs[id].Status = "leased"
	s.handoffs[id].UpdatedAt = time.Now().UTC()
	return l, nil
}

func (s *Store) ReleaseLease(id, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.leases[id]
	if !ok || l.Token != token {
		return ErrLeaseInvalid
	}
	delete(s.leases, id)
	if h, ok := s.handoffs[id]; ok && h.Status == "leased" {
		h.Status = "open"
		h.UpdatedAt = time.Now().UTC()
	}
	return nil
}

// requireLease must be called with s.mu held.
func (s *Store) requireLease(id, token string) error {
	l, ok := s.leases[id]
	if !ok || l.Token != token || l.Expired(time.Now()) {
		return ErrLeaseInvalid
	}
	return nil
}
