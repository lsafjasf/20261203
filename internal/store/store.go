// Package store keeps quarantine records in memory and synchronizes them to a
// JSON file. Every mutation is persisted so the source, reviewer and release
// reason survive restarts and remain searchable.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"docguard/internal/model"
)

// ErrNotFound is returned when no record matches the requested ID.
var ErrNotFound = errors.New("record not found")

// fileData is the on-disk JSON envelope.
type fileData struct {
	Version int             `json:"version"`
	Records []*model.Record `json:"records"`
}

// Store is a mutex-protected, JSON-backed collection of records.
type Store struct {
	mu      sync.RWMutex
	path    string
	records map[string]*model.Record
	order   []string
}

// Open loads existing records from path (if present) and prepares the store.
func Open(path string) (*Store, error) {
	s := &Store{path: path, records: map[string]*model.Record{}}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	var data fileData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	for _, r := range data.Records {
		if r == nil || r.ID == "" {
			continue
		}
		s.records[r.ID] = r
		s.order = append(s.order, r.ID)
	}
	return s, nil
}

// Save adds or replaces a record and persists the full collection.
func (s *Store) Save(rec *model.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.records[rec.ID]; !exists {
		s.order = append(s.order, rec.ID)
	}
	s.records[rec.ID] = rec
	return s.persistLocked()
}

// Get returns a defensive copy of the record for the given ID.
func (s *Store) Get(id string) (*model.Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.records[id]
	if !ok {
		return nil, ErrNotFound
	}
	return clone(rec), nil
}

// Mutate applies change to a cloned record, persists it and returns the copy.
func (s *Store) Mutate(id string, change func(*model.Record) error) (*model.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[id]
	if !ok {
		return nil, ErrNotFound
	}
	work := clone(rec)
	if err := change(work); err != nil {
		return nil, err
	}
	s.records[id] = work
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return clone(work), nil
}

// Search returns newest-first records matching all provided filters.
func (s *Store) Search(q model.SearchQuery) []*model.Record {
	s.mu.RLock()
	defer s.mu.RUnlock()
	kw := strings.ToLower(strings.TrimSpace(q.Keyword))
	out := make([]*model.Record, 0, len(s.order))
	for i := len(s.order) - 1; i >= 0; i-- {
		rec := s.records[s.order[i]]
		if !matches(rec, q, kw) {
			continue
		}
		out = append(out, clone(rec))
	}
	return out
}

func matches(rec *model.Record, q model.SearchQuery, keyword string) bool {
	if q.Status != "" && rec.Status != q.Status {
		return false
	}
	if q.Source != "" && !strings.Contains(strings.ToLower(rec.Source), strings.ToLower(q.Source)) {
		return false
	}
	if q.Code != "" && !contains(rec.FindingCodes, q.Code) {
		return false
	}
	if keyword != "" {
		haystack := strings.ToLower(rec.ID + " " + rec.Source + " " + rec.Content +
			" " + rec.Reason + " " + rec.Status)
		if !strings.Contains(haystack, keyword) {
			return false
		}
	}
	return true
}

func contains(items []string, want string) bool {
	for _, it := range items {
		if it == want {
			return true
		}
	}
	return false
}

// persistLocked writes atomically: temp file in the same directory, then rename.
func (s *Store) persistLocked() error {
	data := fileData{Version: 1, Records: make([]*model.Record, 0, len(s.order))}
	for _, id := range s.order {
		data.Records = append(data.Records, s.records[id])
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".records-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, s.path)
}

func clone(rec *model.Record) *model.Record {
	raw, err := json.Marshal(rec)
	if err != nil {
		panic(err) // only our own types are marshalled here
	}
	var copy model.Record
	if err := json.Unmarshal(raw, &copy); err != nil {
		panic(err)
	}
	return &copy
}
