// Package store persists all service state as plain JSON files with atomic
// writes. It is the single place that touches the data directory.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// ErrNotFound is returned when a requested key or record does not exist.
var ErrNotFound = errors.New("record not found")

// Store manages the JSON files inside a data directory.
type Store struct {
	mu  sync.RWMutex
	dir string
}

// New opens (and if needed creates) a store rooted at dir.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

// Read unmarshals the named JSON file into target. A missing file leaves the
// target at its zero value and returns nil.
func (s *Store) Read(name string, target any) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, err := os.ReadFile(s.path(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, target)
}

// Write atomically replaces the named JSON file with target.
func (s *Store) Write(name string, target any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeLocked(name, target)
}

// WithWrite runs mutate while holding the write lock and persists result.
func (s *Store) WithWrite(name string, result any, mutate func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := mutate(); err != nil {
		return err
	}
	return s.writeLocked(name, result)
}

func (s *Store) writeLocked(name string, target any) error {
	data, err := json.MarshalIndent(target, "", "  ")
	if err != nil {
		return err
	}
	final := s.path(name)
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, final)
}

func (s *Store) path(name string) string {
	return filepath.Join(s.dir, filepath.Clean(name))
}

// Lock / Unlock expose the underlying mutex for multi-file transactions.
func (s *Store) Lock()   { s.mu.Lock() }
func (s *Store) Unlock() { s.mu.Unlock() }

// WriteLocked writes without re-locking; the caller must hold Lock.
func (s *Store) WriteLocked(name string, target any) error {
	return s.writeLocked(name, target)
}

// ReadLocked reads without re-locking; the caller must hold at least a read lock.
func (s *Store) ReadLocked(name string, target any) error {
	data, err := os.ReadFile(s.path(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, target)
}
