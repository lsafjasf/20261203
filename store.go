package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store persists each document type in its own JSON file under dir.
type Store struct {
	dir string
	mu  sync.Mutex
}

func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) path(name string) string {
	return filepath.Join(s.dir, name+".json")
}

// load reads a JSON document into v. Missing file leaves v untouched.
func (s *Store) load(name string, v any) error {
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
	return json.Unmarshal(data, v)
}

// save writes v atomically (temp file + rename).
func (s *Store) save(name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path(name) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(name))
}

// mutate loads name into v, calls fn, then saves v back.
func (s *Store) mutate(name string, v any, fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(name, v); err != nil {
		return fmt.Errorf("load %s: %w", name, err)
	}
	if fn != nil {
		if err := fn(); err != nil {
			return err
		}
	}
	if err := s.save(name, v); err != nil {
		return fmt.Errorf("save %s: %w", name, err)
	}
	return nil
}

// view loads name into v under lock without saving.
func (s *Store) view(name string, v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load(name, v)
}

// put saves v under lock.
func (s *Store) put(name string, v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.save(name, v)
}
