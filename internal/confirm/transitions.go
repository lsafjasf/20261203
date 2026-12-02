package confirm

import (
	"context"
	"time"

	"toolconfirm/internal/archive"
)

// Approve marks a pending confirmation as approved. The client must echo the
// concrete plan version hash it saw, and the stored plan must still hash to
// that value and be unexpired. Any parameter or impact change produces a new
// hash and therefore fails here with ErrHashMismatch.
func (s *Store) Approve(ctx context.Context, id, clientHash string) (Confirmation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.byID[id]
	if !ok {
		return Confirmation{}, ErrNotFound
	}
	c := &e.confirmation

	if c.Status != StatusPending {
		return clone(*c), ErrNotPending
	}
	if !hashEqual(clientHash, c.Plan.Hash) {
		c.LastError = "client approved a different plan version"
		return clone(*c), ErrHashMismatch
	}
	okHash, err := c.Plan.VerifyHash()
	if err != nil || !okHash {
		c.LastError = "stored plan hash no longer matches content"
		return clone(*c), ErrHashMismatch
	}
	if c.Plan.Expired(s.now()) {
		c.Status = StatusExpired
		c.LastError = "approval window elapsed"
		s.archiveLocked(ctx, expiredRecord(*c))
		return clone(*c), ErrExpired
	}

	now := s.now()
	c.Status = StatusApproved
	c.ConfirmedAt = &now
	c.LastError = ""
	s.archiveLocked(ctx, decisionRecord(*c, true))
	return clone(*c), nil
}

// Reject marks a pending confirmation as rejected by the user.
func (s *Store) Reject(ctx context.Context, id, clientHash string) (Confirmation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.byID[id]
	if !ok {
		return Confirmation{}, ErrNotFound
	}
	c := &e.confirmation
	if c.Status != StatusPending {
		return clone(*c), ErrNotPending
	}
	if !hashEqual(clientHash, c.Plan.Hash) {
		c.LastError = "client rejected a different plan version"
		return clone(*c), ErrHashMismatch
	}

	c.Status = StatusRejected
	now := s.now()
	c.ConfirmedAt = &now
	s.archiveLocked(ctx, decisionRecord(*c, false))
	return clone(*c), nil
}

// Execute runs an approved plan exactly once. It holds the per-hash lock so
// concurrent execution attempts serialize; the first one runs the tool and
// later callers receive the stored result instead of repeating the side
// effect. Expired approvals are refused.
func (s *Store) Execute(ctx context.Context, id string) (Confirmation, error) {
	s.mu.Lock()
	e, ok := s.byID[id]
	if !ok {
		s.mu.Unlock()
		return Confirmation{}, ErrNotFound
	}
	c := &e.confirmation
	hash := c.Plan.Hash
	s.mu.Unlock()

	hashMu := s.lockForHash(hash)
	hashMu.Lock()
	defer hashMu.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	if c.Status == StatusExecuted {
		return clone(*c), nil
	}
	if c.Status != StatusApproved {
		return clone(*c), ErrNotApproved
	}
	if c.Plan.Expired(s.now()) {
		c.Status = StatusExpired
		c.LastError = "approval expired before execution"
		s.archiveLocked(ctx, expiredRecord(*c))
		return clone(*c), ErrExpired
	}

	result := s.executor(c.Plan)
	now := s.now()
	c.Status = StatusExecuted
	c.ExecutedAt = &now
	c.Result = result
	s.archiveLocked(ctx, executionRecord(*c))
	return clone(*c), nil
}

// ExpirePending flips pending/approved records past their expiry to expired.
// It is intended for a background sweeper; approval checks also expire lazily.
func (s *Store) ExpirePending(ctx context.Context) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	flushed := 0
	for _, e := range s.byID {
		c := &e.confirmation
		if (c.Status == StatusPending || c.Status == StatusApproved) && c.Plan.Expired(now) {
			c.Status = StatusExpired
			c.LastError = "expired by sweeper"
			flushed++
			s.archiveLocked(ctx, expiredRecord(*c))
		}
	}
	return flushed
}

func (s *Store) archive(ctx context.Context, rec archive.Record) {
	if s.archiver == nil {
		return
	}
	_ = s.archiver.Append(ctx, rec)
}

func (s *Store) archiveLocked(ctx context.Context, rec archive.Record) {
	s.archive(ctx, rec)
}

func decisionRecord(c Confirmation, approved bool) archive.Record {
	kind := archive.KindRejected
	if approved {
		kind = archive.KindApproved
	}
	rec := baseRecord(c, kind)
	rec.Approved = approved
	return rec
}

func expiredRecord(c Confirmation) archive.Record {
	return baseRecord(c, archive.KindExpired)
}

func executionRecord(c Confirmation) archive.Record {
	rec := baseRecord(c, archive.KindResult)
	rec.Result = c.Result
	return rec
}

func baseRecord(c Confirmation, kind archive.Kind) archive.Record {
	return archive.Record{
		Kind:           kind,
		At:             time.Now().UTC(),
		ConfirmationID: c.ID,
		PlanHash:       c.Plan.Hash,
		Version:        c.Plan.Version,
		Tool:           c.Plan.Tool,
		ExpiresAt:      c.Plan.ExpiresAt,
		Scope:          c.Plan.Scope,
	}
}
