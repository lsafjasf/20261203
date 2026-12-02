package handoff

import (
	"path/filepath"
	"time"
)

// SaveCheckpoint validates the writer's lease and plan hash, then persists
// the checkpoint as data/checkpoints/<id>.json.
func (s *Store) SaveCheckpoint(id, token, planHash, owner, note string) (*Checkpoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.handoffs[id]
	if !ok {
		return nil, ErrNotFound
	}
	if err := s.requireLease(id, token); err != nil {
		return nil, err
	}
	if h.PlanHash != "" && planHash != h.PlanHash {
		return nil, ErrPlanHash
	}
	cp := &Checkpoint{
		HandoffID: id,
		PlanHash:  planHash,
		Owner:     owner,
		Note:      note,
		CreatedAt: time.Now().UTC(),
	}
	if err := writeJSON(filepath.Join(s.Dir, "checkpoints", id+".json"), cp); err != nil {
		return nil, err
	}
	h.Status = "checkpointed"
	h.UpdatedAt = time.Now().UTC()
	return cp, nil
}

// SavePermissions validates the lease, then persists the permission
// snapshot as data/permissions/<id>.json.
func (s *Store) SavePermissions(id, token, agent string, allow, deny []string) (*PermissionSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.handoffs[id]; !ok {
		return nil, ErrNotFound
	}
	if err := s.requireLease(id, token); err != nil {
		return nil, err
	}
	snap := &PermissionSnapshot{
		HandoffID: id,
		Agent:     agent,
		Allow:     allow,
		Deny:      deny,
		CreatedAt: time.Now().UTC(),
	}
	if err := writeJSON(filepath.Join(s.Dir, "permissions", id+".json"), snap); err != nil {
		return nil, err
	}
	return snap, nil
}

// AppendReview adds a new immutable version to the review log at
// data/reviews/<id>.json. Existing versions are never modified.
func (s *Store) AppendReview(id, author, body string) (*ReviewLog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.handoffs[id]; !ok {
		return nil, ErrNotFound
	}
	path := filepath.Join(s.Dir, "reviews", id+".json")
	log := &ReviewLog{HandoffID: id}
	if existing, err := readReviewLog(path); err == nil {
		log = existing
	}
	log.Versions = append(log.Versions, ReviewVersion{
		Version:   len(log.Versions) + 1,
		Author:    author,
		Body:      body,
		CreatedAt: time.Now().UTC(),
	})
	if err := writeJSON(path, log); err != nil {
		return nil, err
	}
	return log, nil
}

func (s *Store) Reviews(id string) (*ReviewLog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.handoffs[id]; !ok {
		return nil, ErrNotFound
	}
	log, err := readReviewLog(filepath.Join(s.Dir, "reviews", id+".json"))
	if err != nil {
		return &ReviewLog{HandoffID: id}, nil
	}
	return log, nil
}

func readReviewLog(path string) (*ReviewLog, error) {
	var log ReviewLog
	if err := readJSON(path, &log); err != nil {
		return nil, err
	}
	return &log, nil
}
