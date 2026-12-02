// Package store persists policies, audit records and recovery mappings as
// JSON files under a data directory.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"redactd/internal/redact"
)

// AuditRecord captures one tool-result pass through the redaction pipeline.
type AuditRecord struct {
	AuditID  string       `json:"audit_id"`
	CallID   string       `json:"call_id"`
	Time     time.Time    `json:"time"`
	Tool     string       `json:"tool"`
	Caller   string       `json:"caller"`
	Model    string       `json:"model"`
	Purpose  string       `json:"purpose"`
	Status   string       `json:"status"` // "redacted" or "terminated"
	Hits     []redact.Hit `json:"hits"`
	Policies []string     `json:"policies"` // policy IDs that fired
	Error    string       `json:"error,omitempty"`
}

// AccessLogEntry records every auditor lookup of a recovery mapping.
type AccessLogEntry struct {
	Time    time.Time `json:"time"`
	Auditor string    `json:"auditor"`
	Token   string    `json:"token"`
	Reason  string    `json:"reason"`
	Found   bool      `json:"found"`
}

type recoveryFile struct {
	Mappings  map[string]recoveryEntry `json:"mappings"`
	AccessLog []AccessLogEntry         `json:"access_log"`
}

type recoveryEntry struct {
	CallID    string    `json:"call_id"`
	Path      string    `json:"path"`
	Original  string    `json:"original"`
	CreatedAt time.Time `json:"created_at"`
}

// Store guards the JSON files with a mutex; files are rewritten atomically.
type Store struct {
	dir string
	mu  sync.Mutex
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir}
	seeds := map[string]any{
		"audit.json":    []AuditRecord{},
		"calls.json":    []CallRecord{},
		"recovery.json": recoveryFile{Mappings: map[string]recoveryEntry{}},
	}
	for name, seed := range seeds {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			if err := s.writeJSON(name, seed); err != nil {
				return nil, err
			}
		}
	}
	return s, nil
}

func (s *Store) writeJSON(name string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, name+".tmp")
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, name))
}

func (s *Store) readJSON(name string, v any) error {
	raw, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, v)
}

// Policies loads the redaction policy set.
func (s *Store) Policies() ([]redact.Policy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var doc struct {
		Policies []redact.Policy `json:"policies"`
	}
	if err := s.readJSON("policies.json", &doc); err != nil {
		return nil, fmt.Errorf("load policies: %w", err)
	}
	return doc.Policies, nil
}

// SavePolicies replaces the policy set.
func (s *Store) SavePolicies(policies []redact.Policy) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeJSON("policies.json", map[string]any{"policies": policies})
}

// AppendAudit records an audit entry and returns it.
func (s *Store) AppendAudit(rec AuditRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var records []AuditRecord
	if err := s.readJSON("audit.json", &records); err != nil {
		return err
	}
	records = append(records, rec)
	return s.writeJSON("audit.json", records)
}

// Audits returns all audit records, newest first.
func (s *Store) Audits() ([]AuditRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var records []AuditRecord
	if err := s.readJSON("audit.json", &records); err != nil {
		return nil, err
	}
	for i, j := 0, len(records)-1; i < j; i, j = i+1, j-1 {
		records[i], records[j] = records[j], records[i]
	}
	return records, nil
}
