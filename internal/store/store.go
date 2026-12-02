package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var ErrNotFound = errors.New("not found")

// Store persists every artifact as plain JSON files. A single in-process lock
// serializes writes; each write is atomic via temp-file rename.
type Store struct {
	dir string
	mu  sync.RWMutex
}

type dbShape struct {
	Reports    map[string]*Report    `json:"reports"`
	Clusters   map[string]*Cluster   `json:"clusters"`
	Candidates map[string]*Candidate `json:"candidates"`
	Audit      []AuditEntry          `json:"audit"`
}

func New(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) dbPath() string  { return filepath.Join(s.dir, "db.json") }
func (s *Store) snapDir() string { return filepath.Join(s.dir, "snapshots") }

func (s *Store) load() (*dbShape, error) {
	data, err := os.ReadFile(s.dbPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &dbShape{
				Reports:    map[string]*Report{},
				Clusters:   map[string]*Cluster{},
				Candidates: map[string]*Candidate{},
			}, nil
		}
		return nil, err
	}
	var db dbShape
	if err := json.Unmarshal(data, &db); err != nil {
		return nil, fmt.Errorf("parse %s: %w", s.dbPath(), err)
	}
	if db.Reports == nil {
		db.Reports = map[string]*Report{}
	}
	if db.Clusters == nil {
		db.Clusters = map[string]*Cluster{}
	}
	if db.Candidates == nil {
		db.Candidates = map[string]*Candidate{}
	}
	return &db, nil
}

func (s *Store) persist(db *dbShape) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.dbPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.dbPath())
}

// Mutate runs fn under the write lock and persists once at the end.
func (s *Store) Mutate(fn func(db *dbShape) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.load()
	if err != nil {
		return err
	}
	if err := fn(db); err != nil {
		return err
	}
	return s.persist(db)
}

// View runs fn under the read lock without writing.
func (s *Store) View(fn func(db *dbShape) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	db, err := s.load()
	if err != nil {
		return err
	}
	return fn(db)
}

func NewID(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
}

func candidateKey(a, b string) string {
	parts := []string{a, b}
	sort.Strings(parts)
	return strings.Join(parts, "|")
}

func (s *Store) appendAudit(db *dbShape, action, actor string, detail map[string]any) {
	db.Audit = append(db.Audit, AuditEntry{
		ID:        NewID("aud"),
		Action:    action,
		Actor:     actor,
		Detail:    detail,
		CreatedAt: time.Now().UTC(),
	})
}

// WriteSnapshot stores a split snapshot as its own JSON file under snapshots/.
func (s *Store) WriteSnapshot(snap Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.snapDir(), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(s.snapDir(), snap.ID+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) ListSnapshots() ([]Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, err := os.ReadDir(s.snapDir())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []Snapshot
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.snapDir(), e.Name()))
		if err != nil {
			return nil, err
		}
		var snap Snapshot
		if err := json.Unmarshal(data, &snap); err != nil {
			return nil, err
		}
		out = append(out, snap)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].TakenAt.After(out[j].TakenAt)
	})
	return out, nil
}
