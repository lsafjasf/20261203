// Package store persists domain data as plain JSON files.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

var ErrNotFound = errors.New("record not found")

// Store reads and writes each collection as one JSON file on disk.
type Store struct {
	dir string
	mu  sync.RWMutex
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return &Store{dir: dir}, nil
}

func (s *Store) Dir() string { return s.dir }

// Lock/Unlock allow a service to group several file operations into one
// critical section. Holders must use ReadLocked/WriteLocked while locked.
func (s *Store) Lock()    { s.mu.Lock() }
func (s *Store) Unlock()  { s.mu.Unlock() }
func (s *Store) RLock()   { s.mu.RLock() }
func (s *Store) RUnlock() { s.mu.RUnlock() }

// ReadLocked loads a file while the caller already holds a lock.
func (s *Store) ReadLocked(filename string, dst any) error {
	return s.loadLocked(filename, dst)
}

// WriteLocked saves a file while the caller already holds a lock.
func (s *Store) WriteLocked(filename string, value any) error {
	return s.saveLocked(filename, value)
}

// Load decodes filename into dst. A missing file leaves dst untouched.
func (s *Store) Load(filename string, dst any) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	path := filepath.Join(s.dir, filename)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, dst)
}

// Save atomically replaces filename with the JSON encoding of value.
func (s *Store) Save(filename string, value any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(filename, value)
}

func (s *Store) saveLocked(filename string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir, filename)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Mutate runs fn while holding the write lock and persists dst back to filename.
func (s *Store) Mutate(filename string, dst any, fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(filename, dst); err != nil {
		return err
	}
	if err := fn(); err != nil {
		return err
	}
	return s.saveLocked(filename, dst)
}

func (s *Store) loadLocked(filename string, dst any) error {
	path := filepath.Join(s.dir, filename)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, dst)
}
