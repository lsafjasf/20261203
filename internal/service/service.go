// Package service contains the business logic for session branching:
// forks with context snapshots, side-effect replay, merges and exports.
package service

import (
	"fmt"
	"time"

	"branchd/internal/domain"
	"branchd/internal/store"
)

// Service coordinates the JSON-backed collections.
type Service struct {
	store *store.Store
	now   func() time.Time
}

// New constructs a service over the given store.
func New(st *store.Store) *Service {
	return &Service{store: st, now: time.Now}
}

// CreateSession persists a session, its main branch and an empty snapshot.
func (s *Service) CreateSession(title string, config domain.ModelConfig) (*domain.Session, *domain.Branch, error) {
	now := s.now().UTC()
	if title == "" {
		title = "未命名会话"
	}
	if config.Provider == "" {
		config = DefaultConfig(1)
	}
	session := &domain.Session{
		ID:        domain.NewID("sess"),
		Title:     title,
		CreatedAt: now,
		UpdatedAt: now,
		Metadata:  map[string]string{},
	}
	branch := &domain.Branch{
		ID:          domain.NewID("br"),
		SessionID:   session.ID,
		Name:        "main",
		CreatedAt:   now,
		ModelConfig: config,
		Color:       "#4f8cff",
	}
	snapshot := &domain.ContextSnapshot{
		ID:           domain.NewID("snap"),
		BranchID:     branch.ID,
		MessageIDs:   []string{},
		RetrievalIDs: []string{},
		CreatedAt:    now,
	}
	branch.ContextSnapshotID = snapshot.ID
	session.ActiveBranch = branch.ID

	if err := s.store.Sessions.Add(*session); err != nil {
		return nil, nil, err
	}
	if err := s.store.Branches.Add(*branch); err != nil {
		return nil, nil, err
	}
	if err := s.store.Snapshots.Add(*snapshot); err != nil {
		return nil, nil, err
	}
	return session, branch, nil
}

// DefaultConfig returns the standard model configuration at a version.
func DefaultConfig(version int) domain.ModelConfig {
	return domain.ModelConfig{
		Provider:     "local-mock",
		Model:        "mock-1",
		Temperature:  0.7,
		MaxTokens:    2048,
		SystemPrompt: "你是会话分支演示助手，所有数据均为本地 mock。",
		Options:      map[string]string{"stream": "true"},
		Version:      version,
	}
}

func (s *Service) session(id string) (*domain.Session, error) {
	session, ok := s.store.Sessions.Find(func(candidate *domain.Session) bool {
		return candidate.ID == id
	})
	if !ok {
		return nil, fmt.Errorf("session %s: %w", id, store.ErrNotFound)
	}
	return session, nil
}

func (s *Service) branch(id string) (*domain.Branch, error) {
	branch, ok := s.store.Branches.Find(func(candidate *domain.Branch) bool {
		return candidate.ID == id
	})
	if !ok {
		return nil, fmt.Errorf("branch %s: %w", id, store.ErrNotFound)
	}
	return branch, nil
}

// GetSession returns the session aggregate.
func (s *Service) GetSession(id string) (*domain.Session, error) {
	return s.session(id)
}

// ListSessions returns every session, newest first.
func (s *Service) ListSessions() []domain.Session {
	all := s.store.Sessions.All()
	for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
		all[i], all[j] = all[j], all[i]
	}
	return all
}
