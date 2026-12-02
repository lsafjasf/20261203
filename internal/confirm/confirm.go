// Package confirm holds the confirmation state machine.
//
// Submitting the same action concurrently is serialized per plan hash and the
// pending confirmation created by the first caller is reused, so side effects
// are never scheduled twice. A confirmation binds a concrete plan version
// (plan hash) and an expiry time: changing tool parameters or the impact scope
// yields a new hash and therefore forces a fresh approval.
package confirm

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"toolconfirm/internal/archive"
	"toolconfirm/internal/mock"
	"toolconfirm/internal/plan"
)

// Status is the lifecycle state of a confirmation.
type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
	StatusRejected Status = "rejected"
	StatusExpired  Status = "expired"
	StatusExecuted Status = "executed"
)

// Sentinel errors returned by the store.
var (
	ErrNotFound     = errors.New("confirmation not found")
	ErrHashMismatch = errors.New("plan hash mismatch: re-approval required")
	ErrExpired      = errors.New("confirmation has expired")
	ErrNotPending   = errors.New("confirmation is not awaiting approval")
	ErrNotApproved  = errors.New("confirmation has not been approved")
)

// DefaultTTL is how long an approval remains valid.
const DefaultTTL = 5 * time.Minute

// Confirmation is an immutable-by-API record of one approval flow.
type Confirmation struct {
	ID          string         `json:"id"`
	Plan        plan.Plan      `json:"plan"`
	Impact      mock.Impact    `json:"impact"`
	Status      Status         `json:"status"`
	CreatedAt   time.Time      `json:"createdAt"`
	ConfirmedAt *time.Time     `json:"confirmedAt,omitempty"`
	ExecutedAt  *time.Time     `json:"executedAt,omitempty"`
	Result      map[string]any `json:"result,omitempty"`
	LastError   string         `json:"lastError,omitempty"`
}

// Archiver is the sink used to persist plan hashes and execution results.
type Archiver interface {
	Append(ctx context.Context, record archive.Record) error
}

// Executor runs an approved plan. It is an interface point so tests can
// observe that a side effect runs at most once.
type Executor func(p plan.Plan) map[string]any

type entry struct {
	confirmation Confirmation
}

// Store is an in-memory confirmation store safe for concurrent use.
type Store struct {
	mu        sync.Mutex
	byID      map[string]*entry
	index     map[string]string // active plan hash -> confirmation id
	hashLocks map[string]*sync.Mutex

	archiver Archiver
	executor Executor
	now      func() time.Time
	ttl      time.Duration
}

// NewStore creates a store. archiver may be nil to disable persistence.
func NewStore(archiver Archiver, executor Executor) *Store {
	if executor == nil {
		executor = mock.Execute
	}
	return &Store{
		byID:      make(map[string]*entry),
		index:     make(map[string]string),
		hashLocks: make(map[string]*sync.Mutex),
		archiver:  archiver,
		executor:  executor,
		now:       func() time.Time { return time.Now().UTC() },
		ttl:       DefaultTTL,
	}
}

// WithClock overrides the time source (used by tests) and returns the store.
func (s *Store) WithClock(now func() time.Time) *Store {
	s.now = func() time.Time { return now().UTC() }
	return s
}

// WithTTL overrides the approval lifetime and returns the store.
func (s *Store) WithTTL(ttl time.Duration) *Store {
	s.ttl = ttl
	return s
}

// Submit resolves the local mock impact, builds a versioned plan and returns a
// pending confirmation. Concurrent calls with identical content block on the
// same plan-hash lock and reuse the first caller's pending confirmation.
func (s *Store) Submit(ctx context.Context, tool string, params map[string]any) (Confirmation, error) {
	impact := mock.ResolveImpact(tool, params)
	scope := mock.ScopeFor(impact)
	p, err := plan.New(tool, params, scope, s.now(), s.ttl)
	if err != nil {
		return Confirmation{}, err
	}

	hashMu := s.lockForHash(p.Hash)
	hashMu.Lock()
	defer hashMu.Unlock()

	s.mu.Lock()
	if id, ok := s.index[p.Hash]; ok {
		existing := s.byID[id].confirmation
		if reusable(existing, s.now()) {
			s.mu.Unlock()
			return clone(existing), nil
		}
		delete(s.index, p.Hash)
	}

	id, err := newID()
	if err != nil {
		s.mu.Unlock()
		return Confirmation{}, err
	}
	confirmation := Confirmation{
		ID:        id,
		Plan:      p,
		Impact:    impact,
		Status:    StatusPending,
		CreatedAt: s.now(),
	}
	s.byID[id] = &entry{confirmation: confirmation}
	s.index[p.Hash] = id
	s.mu.Unlock()

	s.archive(ctx, archive.Record{
		Kind:           archive.KindPlan,
		At:             confirmation.CreatedAt,
		ConfirmationID: id,
		PlanHash:       p.Hash,
		Version:        p.Version,
		Tool:           p.Tool,
		ExpiresAt:      p.ExpiresAt,
		Scope:          p.Scope,
	})
	return clone(confirmation), nil
}

// reusable reports whether an existing confirmation still represents the
// submitted plan: pending/approved/executed records are reused until they
// expire; executed results are reused forever (no duplicated side effect).
func reusable(c Confirmation, now time.Time) bool {
	switch c.Status {
	case StatusPending, StatusApproved:
		return !c.Plan.Expired(now)
	case StatusExecuted:
		return true
	default:
		return false
	}
}

// Get returns a confirmation by id.
func (s *Store) Get(id string) (Confirmation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.byID[id]
	if !ok {
		return Confirmation{}, ErrNotFound
	}
	return clone(e.confirmation), nil
}

func (s *Store) lockForHash(hash string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	hashMu, ok := s.hashLocks[hash]
	if !ok {
		hashMu = &sync.Mutex{}
		s.hashLocks[hash] = hashMu
	}
	return hashMu
}

func newID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate confirmation id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

func clone(c Confirmation) Confirmation {
	copyMap := func(in map[string]any) map[string]any {
		if in == nil {
			return nil
		}
		out := make(map[string]any, len(in))
		for k, v := range in {
			out[k] = v
		}
		return out
	}
	c.Plan.Params = copyMap(c.Plan.Params)
	c.Plan.Scope.Actions = append([]string(nil), c.Plan.Scope.Actions...)
	c.Plan.Scope.Resources = append([]string(nil), c.Plan.Scope.Resources...)
	c.Impact.Actions = append([]string(nil), c.Impact.Actions...)
	c.Impact.Resources = append([]string(nil), c.Impact.Resources...)
	c.Result = copyMap(c.Result)
	return c
}

func hashEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
