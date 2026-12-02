package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"briefing/internal/models"
)

var ErrNotFound = errors.New("briefing not found")

// Store persists the management briefing to a single JSON file.
// A mutex guards in-memory state; saves are atomic via temp file + rename.
type Store struct {
	mu       sync.RWMutex
	path     string
	briefing *models.Briefing
}

func New(path string) (*Store, error) {
	s := &Store{path: path}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.briefing = nil
		return nil
	}
	if err != nil {
		return err
	}
	var b models.Briefing
	if err := json.Unmarshal(data, &b); err != nil {
		return err
	}
	s.briefing = &b
	return nil
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s.briefing, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Get returns a deep copy so callers can never mutate state without Save.
func (s *Store) Get() (*models.Briefing, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.briefing == nil {
		return nil, ErrNotFound
	}
	return cloneBriefing(s.briefing), nil
}

// Save replaces the whole briefing and writes it through to disk.
func (s *Store) Save(b *models.Briefing) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.briefing = cloneBriefing(b)
	return s.saveLocked()
}

// Mutate runs fn under the write lock, persists afterwards and returns the
// updated copy. fn edits the briefing pointer in place.
func (s *Store) Mutate(fn func(*models.Briefing) error) (*models.Briefing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.briefing == nil {
		return nil, ErrNotFound
	}
	if err := fn(s.briefing); err != nil {
		return nil, err
	}
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return cloneBriefing(s.briefing), nil
}

func cloneBriefing(b *models.Briefing) *models.Briefing {
	data, _ := json.Marshal(b)
	var out models.Briefing
	_ = json.Unmarshal(data, &out)
	return &out
}
