// Package store persists the appeal workflow as plain JSON files under a data
// directory: rules.json holds immutable rule-version snapshots, state.json
// holds original outputs / appeals / revocations / rollback records, and
// audit.jsonl is an append-only operator log. All state mutations are
// serialized by a mutex and every state write is atomic (temp file + rename).
package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"appealguard/internal/domain"
)

const (
	stateFile = "state.json"
	rulesFile = "rules.json"
	auditFile = "audit.jsonl"
	fileMode  = 0o644
	dirMode   = 0o755
)

// Store is a concurrency-safe JSON file store.
type Store struct {
	dir       string
	rulesSeed []byte

	mu       sync.Mutex
	auditMu  sync.Mutex
	state    *domain.State
	rules    *domain.RulesFile
	auditSeq int
}

// New opens (or initializes) the store in dir. rulesSeed is the embedded
// canonical data/rules.json used when the directory has no rules.json yet.
func New(dir string, rulesSeed []byte) (*Store, error) {
	if dir == "" {
		dir = "data"
	}
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	s := &Store{dir: dir, rulesSeed: rulesSeed}

	rules, err := s.loadRules()
	if err != nil {
		return nil, err
	}
	s.rules = rules

	state, err := s.loadState()
	if err != nil {
		return nil, err
	}
	if state == nil {
		state = domain.NewState(rules.CurrentVersion)
		if err := s.persistState(state); err != nil {
			return nil, err
		}
	}
	if state.ActiveRuleVersion == "" {
		state.ActiveRuleVersion = rules.CurrentVersion
	}
	s.state = state
	return s, nil
}

// Dir returns the data directory.
func (s *Store) Dir() string { return s.dir }

// Rules returns the immutable rule catalog. The caller must not mutate it.
func (s *Store) Rules() *domain.RulesFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rules
}

func (s *Store) rulesPath() string { return filepath.Join(s.dir, rulesFile) }
func (s *Store) statePath() string { return filepath.Join(s.dir, stateFile) }
func (s *Store) auditPath() string { return filepath.Join(s.dir, auditFile) }

func (s *Store) loadRules() (*domain.RulesFile, error) {
	path := s.rulesPath()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if len(s.rulesSeed) == 0 {
			return nil, fmt.Errorf("rules.json missing and no embedded seed")
		}
		if err := os.WriteFile(path, s.rulesSeed, fileMode); err != nil {
			return nil, fmt.Errorf("write rules seed: %w", err)
		}
		data = s.rulesSeed
	} else if err != nil {
		return nil, err
	}
	var rf domain.RulesFile
	if err := json.Unmarshal(data, &rf); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if rf.CurrentVersion == "" || len(rf.Versions) == 0 {
		return nil, fmt.Errorf("rules catalog %s is empty", path)
	}
	return &rf, nil
}

func (s *Store) loadState() (*domain.State, error) {
	data, err := os.ReadFile(s.statePath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var st domain.State
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("parse %s: %w", s.statePath(), err)
	}
	if st.Outputs == nil {
		st.Outputs = map[string]*domain.OriginalOutput{}
	}
	if st.Appeals == nil {
		st.Appeals = map[string]*domain.Appeal{}
	}
	if st.Revocations == nil {
		st.Revocations = map[string]domain.Revocation{}
	}
	return &st, nil
}

func (s *Store) persistState(st *domain.State) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.statePath() + ".tmp"
	if err := os.WriteFile(tmp, data, fileMode); err != nil {
		return err
	}
	return os.Rename(tmp, s.statePath())
}

// Update runs fn against the live state under the write lock and persists the
// whole state atomically when fn returns nil. Returning an error aborts the
// mutation and leaves the persisted state untouched. This is the CAS point
// that makes concurrent reviewer decisions resolve to exactly one winner.
func (s *Store) Update(fn func(st *domain.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.state); err != nil {
		return err
	}
	return s.persistState(s.state)
}

// View runs fn under the lock with the current state.
func (s *Store) View(fn func(st *domain.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn(s.state)
}

// NextID allocates a monotonic, persisted sequence number and returns a
// prefixed identifier such as "APL-0007".
func (s *Store) NextID(prefix string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Seq++
	_ = s.persistState(s.state)
	return fmt.Sprintf("%s-%04d", prefix, s.state.Seq)
}

// AppendAudit appends one operator action as a JSONL line. It is safe for
// concurrent use and never blocks on state writes.
func (s *Store) AppendAudit(action, actor string, detail map[string]any) domain.AuditEntry {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	s.auditSeq++
	entry := domain.AuditEntry{
		ID:     fmt.Sprintf("AUD-%06d", s.auditSeq),
		At:     time.Now().UTC(),
		Action: action,
		Actor:  actor,
		Detail: detail,
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return entry
	}
	f, err := os.OpenFile(s.auditPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, fileMode)
	if err != nil {
		return entry
	}
	defer f.Close()
	_, _ = f.Write(append(line, '\n'))
	return entry
}

// ListAudit reads the JSONL audit log newest-first.
func (s *Store) ListAudit(limit int) ([]domain.AuditEntry, error) {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	f, err := os.Open(s.auditPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var entries []domain.AuditEntry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := bytesTrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var entry domain.AuditEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			continue
		}
		entries = append(entries, entry)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	// Reverse to newest-first.
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
	}
	return entries, nil
}

// Reset wipes runtime state and the audit log, then reinitializes an empty
// state pointing at the catalog current version. Rules catalog is kept.
func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = domain.NewState(s.rules.CurrentVersion)
	if err := s.persistState(s.state); err != nil {
		return err
	}
	s.auditMu.Lock()
	s.auditSeq = 0
	s.auditMu.Unlock()
	if err := os.Remove(s.auditPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func bytesTrimSpace(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t' || b[0] == '\r' || b[0] == '\n') {
		b = b[1:]
	}
	for len(b) > 0 && (b[len(b)-1] == ' ' || b[len(b)-1] == '\t' || b[len(b)-1] == '\r' || b[len(b)-1] == '\n') {
		b = b[:len(b)-1]
	}
	return b
}
