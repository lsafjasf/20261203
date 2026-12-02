package store

import (
	"errors"
	"time"

	"codereview/internal/models"
)

// ErrConflict signals an optimistic-concurrency mismatch between reviewers.
var ErrConflict = errors.New("conflict: finding was modified by another reviewer")

// ErrSeverityLocked is returned while a severity lock is held.
var ErrSeverityLocked = errors.New("severity is locked")

// EditRequest carries one human edit with the revision the UI last saw.
type EditRequest struct {
	Author       string `json:"author"`
	Value        string `json:"value"`
	BaseRevision int    `json:"baseRevision"`
	Reason       string `json:"reason,omitempty"`
}

func (s *Store) recordConflict(f *models.Finding, field, currentValue string, req EditRequest, now time.Time) {
	if f.Conflict == nil {
		f.Conflict = &models.Conflict{Open: true}
	}
	f.Conflict.Open = true
	f.Conflict.UpdatedAt = now
	f.Conflict.Attempts = append(f.Conflict.Attempts, models.ConflictAttempt{
		Author:    req.Author,
		Field:     field,
		OldValue:  currentValue,
		NewValue:  req.Value,
		BaseRev:   req.BaseRevision,
		CreatedAt: now,
	})
}

func divergent(baseRev, currentRev int, proposed, current string) bool {
	return baseRev != currentRev && proposed != current
}

// UpdateCategory changes the human classification with optimistic concurrency.
// Divergent concurrent edits are recorded and surfaced as open conflicts.
func (s *Store) UpdateCategory(id string, req EditRequest) (*models.Finding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := s.Find(id)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if divergent(req.BaseRevision, f.Revision, req.Value, f.Category) {
		s.recordConflict(f, models.FieldCategory, f.Category, req, now)
		_ = s.persist()
		return f, ErrConflict
	}
	if req.Value != f.Category {
		f.Versions = append(f.Versions, models.Version{
			Field: models.FieldCategory, OldValue: f.Category, NewValue: req.Value,
			Author: req.Author, Reason: req.Reason, CreatedAt: now,
		})
		f.Category = req.Value
		f.Revision++
		f.UpdatedAt = now
	}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return f, nil
}

// UpdateSeverity refuses changes while the severity lock is held.
func (s *Store) UpdateSeverity(id string, req EditRequest) (*models.Finding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := s.Find(id)
	if err != nil {
		return nil, err
	}
	if f.SeverityLocked {
		return f, ErrSeverityLocked
	}
	now := time.Now()
	if divergent(req.BaseRevision, f.Revision, req.Value, f.Severity) {
		s.recordConflict(f, models.FieldSeverity, f.Severity, req, now)
		_ = s.persist()
		return f, ErrConflict
	}
	if req.Value != f.Severity {
		f.Versions = append(f.Versions, models.Version{
			Field: models.FieldSeverity, OldValue: f.Severity, NewValue: req.Value,
			Author: req.Author, Reason: req.Reason, CreatedAt: now,
		})
		f.Severity = req.Value
		f.Revision++
		f.UpdatedAt = now
	}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return f, nil
}

// SetSeverityLock toggles the severity lock; both actions are versioned.
func (s *Store) SetSeverityLock(id, author string, locked bool) (*models.Finding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := s.Find(id)
	if err != nil {
		return nil, err
	}
	if f.SeverityLocked != locked {
		f.Versions = append(f.Versions, models.Version{
			Field:    models.FieldSeverity,
			OldValue: boolText(f.SeverityLocked), NewValue: boolText(locked),
			Author: author, CreatedAt: time.Now(),
		})
		f.SeverityLocked = locked
		f.Revision++
		f.UpdatedAt = time.Now()
	}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return f, nil
}

// SetResolve changes resolution state only through explicit human action.
// Scans never call this, so resolved items cannot auto-reopen.
func (s *Store) SetResolve(id, author string, resolved bool, reason string) (*models.Finding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := s.Find(id)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if resolved && f.Status != models.StatusResolved {
		f.Versions = append(f.Versions, models.Version{
			Field: models.FieldStatus, OldValue: f.Status, NewValue: models.StatusResolved,
			Author: author, Reason: reason, CreatedAt: now,
		})
		f.Status = models.StatusResolved
		f.ResolvedAt = &now
		f.ResolvedBy = author
		f.Revision++
		f.UpdatedAt = now
	}
	if !resolved && f.Status == models.StatusResolved {
		f.Versions = append(f.Versions, models.Version{
			Field: models.FieldStatus, OldValue: models.StatusResolved, NewValue: models.StatusOpen,
			Author: author, Reason: reason, CreatedAt: now,
		})
		f.Status = models.StatusOpen
		f.ResolvedAt = nil
		f.ResolvedBy = ""
		f.Stale = false
		f.Revision++
		f.UpdatedAt = now
	}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return f, nil
}

// UpdateComment edits the consolidated human comment and keeps its own history.
func (s *Store) UpdateComment(id string, req EditRequest) (*models.Finding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := s.Find(id)
	if err != nil {
		return nil, err
	}
	if req.BaseRevision != f.Revision && req.Value != f.Comment {
		s.recordConflict(f, models.FieldComment, f.Comment, req, time.Now())
		_ = s.persist()
		return f, ErrConflict
	}
	now := time.Now()
	if req.Value != f.Comment {
		f.CommentVersions = append(f.CommentVersions, models.Version{
			Field: models.FieldComment, OldValue: f.Comment, NewValue: req.Value,
			Author: req.Author, Reason: req.Reason, CreatedAt: now,
		})
		f.Comment = req.Value
		f.Revision++
		f.UpdatedAt = now
	}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return f, nil
}

// ResolveConflict closes an open conflict banner after human triage.
func (s *Store) ResolveConflict(id, author string) (*models.Finding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := s.Find(id)
	if err != nil {
		return nil, err
	}
	if f.Conflict != nil && f.Conflict.Open {
		f.Conflict.Open = false
		f.Conflict.UpdatedAt = time.Now()
		f.UpdatedAt = time.Now()
	}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return f, nil
}

func boolText(b bool) string {
	if b {
		return "locked"
	}
	return "unlocked"
}
