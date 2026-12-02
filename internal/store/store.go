package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"codereview/internal/models"
	"codereview/internal/suggest"
)

// ErrNotFound is returned when a finding id does not exist.
var ErrNotFound = errors.New("finding not found")

// Store persists findings and scan state to a single JSON file.
// All mutations are serialized; reads share a RWMutex and writes are atomic
// (temp file + rename) so concurrent HTTP handlers never observe a partial file.
type Store struct {
	mu        sync.RWMutex
	path      string
	findings  []*models.Finding
	state     models.ScanState
	suggester suggest.Suggester
}

// New loads the JSON file at path, initializing an empty store when absent.
func New(path string) (*Store, error) {
	s := &Store{
		path: path,
		state: models.ScanState{
			Files:       map[string]models.FileState{},
			ThreadFiles: map[string]time.Time{},
		},
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, err
	}
	var envelope models.StoreFile
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	s.findings = envelope.Findings
	s.state = envelope.State
	if s.state.Files == nil {
		s.state.Files = map[string]models.FileState{}
	}
	if s.state.ThreadFiles == nil {
		s.state.ThreadFiles = map[string]time.Time{}
	}
	return s, nil
}

// WithSuggester attaches the mock used to merge suggestions on repeated scans.
func (s *Store) WithSuggester(sg suggest.Suggester) *Store {
	s.suggester = sg
	return s
}

// persist writes the current state. Caller must hold the write lock.
func (s *Store) persist() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	envelope := models.StoreFile{
		Findings:  s.findings,
		State:     s.state,
		UpdatedAt: time.Now(),
	}
	data, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, ".store-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, s.path)
}

// Snapshot returns deep-enough copies for safe serialization without holding the lock.
func (s *Store) Snapshot() ([]*models.Finding, models.ScanState) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*models.Finding, len(s.findings))
	for i, f := range s.findings {
		cp := *f
		out[i] = &cp
	}
	state := s.state
	state.Files = mapsClone(state.Files)
	state.ThreadFiles = mapsClone(state.ThreadFiles)
	return out, state
}

// Find returns a finding by id, or ErrNotFound. Caller decides locking.
func (s *Store) Find(id string) (*models.Finding, error) {
	for _, f := range s.findings {
		if f.ID == id {
			return f, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
}

func mapsClone[V any](in map[string]V) map[string]V {
	out := make(map[string]V, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
