// Package store persists the error-text catalog in plain JSON files.
//
// Every write is serialized with a mutex and flushed atomically via
// temp-file + rename, so concurrent HTTP requests never corrupt the files.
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

	"errortexts/internal/domain"
)

var (
	ErrNotFound      = errors.New("store: resource not found")
	ErrConflict      = errors.New("store: conflicting resource")
	ErrNoSameVersion = errors.New("store: no published copy in the same process version; cross-version fallback is forbidden")
)

// ChangeRecord is a version/audit record. Every support-process update and
// every publish event is appended here and persisted to changelog.json.
type ChangeRecord struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	ProcessID   string    `json:"processId,omitempty"`
	FromVersion int       `json:"fromVersion,omitempty"`
	ToVersion   int       `json:"toVersion,omitempty"`
	EntryID     string    `json:"entryId,omitempty"`
	Reason      string    `json:"reason,omitempty"`
	At          time.Time `json:"at"`
}

type meta struct {
	Counters map[string]int `json:"counters"`
}

// Store is a JSON-file backed implementation of the catalog.
type Store struct {
	dir string
	mu  sync.Mutex

	Processes  []domain.Process   `json:"processes"`
	ErrorCodes []domain.ErrorCode `json:"errorCodes"`
	Entries    []domain.TextEntry `json:"entries"`
	Changelog  []ChangeRecord     `json:"changelog"`
	Meta       meta               `json:"meta"`
}

// Open loads all JSON files from dir, initializing empty ones as needed.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		dir:  dir,
		Meta: meta{Counters: map[string]int{}},
	}
	if err := s.loadFile("processes.json", &s.Processes); err != nil {
		return nil, err
	}
	if err := s.loadFile("error_codes.json", &s.ErrorCodes); err != nil {
		return nil, err
	}
	if err := s.loadFile("entries.json", &s.Entries); err != nil {
		return nil, err
	}
	if err := s.loadFile("changelog.json", &s.Changelog); err != nil {
		return nil, err
	}
	if err := s.loadFile("meta.json", &s.Meta); err != nil {
		return nil, err
	}
	if s.Meta.Counters == nil {
		s.Meta.Counters = map[string]int{}
	}
	return s, nil
}

func (s *Store) loadFile(name string, target any) error {
	path := filepath.Join(s.dir, name)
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
	return json.Unmarshal(data, target)
}

func (s *Store) writeFile(name string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	path := filepath.Join(s.dir, name)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// persist flushes every collection. Callers must hold s.mu.
func (s *Store) persist() error {
	if err := s.writeFile("processes.json", s.Processes); err != nil {
		return err
	}
	if err := s.writeFile("error_codes.json", s.ErrorCodes); err != nil {
		return err
	}
	if err := s.writeFile("entries.json", s.Entries); err != nil {
		return err
	}
	if err := s.writeFile("changelog.json", s.Changelog); err != nil {
		return err
	}
	return s.writeFile("meta.json", s.Meta)
}

func (s *Store) nextID(prefix string) string {
	s.Meta.Counters[prefix]++
	return fmt.Sprintf("%s-%d", prefix, s.Meta.Counters[prefix])
}

// CreateProcess adds the first version (1) of a support process.
func (s *Store) CreateProcess(id, name, description string) (*domain.Process, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("process id is required")
	}
	for _, p := range s.Processes {
		if p.ID == id {
			return nil, fmt.Errorf("%w: process %s already exists", ErrConflict, id)
		}
	}
	process := domain.Process{
		ID: id, Name: name, Version: 1,
		Description: description, UpdatedAt: time.Now().UTC(),
	}
	s.Processes = append(s.Processes, process)
	s.Changelog = append(s.Changelog, ChangeRecord{
		ID: s.nextID("chg"), Type: "process_create",
		ProcessID: id, ToVersion: 1, At: process.UpdatedAt,
	})
	if err := s.persist(); err != nil {
		return nil, err
	}
	return &process, nil
}

// CurrentProcessVersion returns the highest version row for a process family.
func (s *Store) CurrentProcessVersion(id string) (domain.Process, error) {
	var best domain.Process
	found := false
	for _, p := range s.Processes {
		if p.ID == id && (!found || p.Version > best.Version) {
			best, found = p, true
		}
	}
	if !found {
		return best, fmt.Errorf("%w: process %s", ErrNotFound, id)
	}
	return best, nil
}

// ListProcesses returns all process version rows, sorted by id then version.
func (s *Store) ListProcesses() []domain.Process {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.Process, len(s.Processes))
	copy(out, s.Processes)
	sort.Slice(out, func(i, j int) bool {
		if out[i].ID != out[j].ID {
			return out[i].ID < out[j].ID
		}
		return out[i].Version < out[j].Version
	})
	return out
}

// CreateErrorCode registers a catalogued error code.
func (s *Store) CreateErrorCode(code, name string) (*domain.ErrorCode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, errors.New("error code is required")
	}
	for _, ec := range s.ErrorCodes {
		if ec.Code == code {
			return nil, fmt.Errorf("%w: error code %s already exists", ErrConflict, code)
		}
	}
	ec := domain.ErrorCode{Code: code, Name: name, CreatedAt: time.Now().UTC()}
	s.ErrorCodes = append(s.ErrorCodes, ec)
	if err := s.persist(); err != nil {
		return nil, err
	}
	return &ec, nil
}

// ListErrorCodes returns all registered error codes.
func (s *Store) ListErrorCodes() []domain.ErrorCode {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.ErrorCode, len(s.ErrorCodes))
	copy(out, s.ErrorCodes)
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// ListChangelog returns version/audit records, newest last.
func (s *Store) ListChangelog() []ChangeRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ChangeRecord, len(s.Changelog))
	copy(out, s.Changelog)
	return out
}
