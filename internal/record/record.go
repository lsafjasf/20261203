// Package record persists the per-document isolation record (reviewer,
// source, isolation version, handler) as JSON and appends security audit
// entries to a JSONL audit log.
package record

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"docguard/internal/detect"
	"docguard/internal/isolate"
	"docguard/internal/pipeline"
)

// Record is the JSON document written for every processed external file.
type Record struct {
	DocumentID       string                     `json:"documentId"`
	Source           string                     `json:"source"`
	Reviewer         string                     `json:"reviewer"`
	Handler          string                     `json:"handler"`
	IsolationVersion string                     `json:"isolationVersion"`
	Detector         string                     `json:"detector"`
	ProcessedAt      time.Time                  `json:"processedAt"`
	FragmentTotal    int                        `json:"fragmentTotal"`
	Quarantined      []pipeline.QuarantineEntry `json:"quarantined"`
	IsolatedFile     string                     `json:"isolatedFile"`
}

// Meta carries the human and provenance fields of a record.
type Meta struct {
	DocumentID string
	Source     string
	Reviewer   string
	Handler    string
}

// Store writes records and audit entries under one output directory.
type Store struct {
	Dir string
}

// NewStore creates the output directory if needed.
func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create store dir: %w", err)
	}
	return &Store{Dir: dir}, nil
}

// Save persists the isolated content, the JSON record, and the audit trail
// for one processed document.
func (s *Store) Save(meta Meta, res pipeline.Result, now time.Time) (*Record, error) {
	isolatedName := meta.DocumentID + ".isolated.txt"
	isolatedPath := filepath.Join(s.Dir, isolatedName)
	if err := os.WriteFile(isolatedPath, []byte(res.Envelope.String()), 0o644); err != nil {
		return nil, fmt.Errorf("write isolated content: %w", err)
	}

	rec := &Record{
		DocumentID:       meta.DocumentID,
		Source:           meta.Source,
		Reviewer:         meta.Reviewer,
		Handler:          meta.Handler,
		IsolationVersion: isolate.Version,
		Detector:         detect.DetectorName,
		ProcessedAt:      now.UTC(),
		FragmentTotal:    res.Total,
		Quarantined:      res.Quarantined,
		IsolatedFile:     isolatedName,
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal record: %w", err)
	}
	if err := os.WriteFile(s.RecordPath(meta.DocumentID), data, 0o644); err != nil {
		return nil, fmt.Errorf("write record: %w", err)
	}

	if err := s.appendAudit(rec); err != nil {
		return nil, err
	}
	return rec, nil
}

// RecordPath returns the JSON record path for a document.
func (s *Store) RecordPath(documentID string) string {
	return filepath.Join(s.Dir, documentID+".record.json")
}

// AuditPath returns the JSONL security audit log path.
func (s *Store) AuditPath() string {
	return filepath.Join(s.Dir, "audit.log")
}

// auditEntry is one line in the security audit log.
type auditEntry struct {
	Timestamp  time.Time `json:"timestamp"`
	Action     string    `json:"action"`
	DocumentID string    `json:"documentId"`
	Source     string    `json:"source"`
	Reviewer   string    `json:"reviewer"`
	Handler    string    `json:"handler"`
	Detector   string    `json:"detector"`
	FragmentID string    `json:"fragmentId,omitempty"`
	Reasons    []string  `json:"reasons,omitempty"`
	Original   string    `json:"original,omitempty"`
}

// appendAudit writes one entry for the document and one per quarantined
// fragment, keeping the original fragment text for forensic review.
func (s *Store) appendAudit(rec *Record) error {
	f, err := os.OpenFile(s.AuditPath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open audit log: %w", err)
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	base := auditEntry{
		Timestamp:  rec.ProcessedAt,
		DocumentID: rec.DocumentID,
		Source:     rec.Source,
		Reviewer:   rec.Reviewer,
		Handler:    rec.Handler,
		Detector:   rec.Detector,
	}
	entry := base
	entry.Action = "document.isolated"
	if err := enc.Encode(entry); err != nil {
		return fmt.Errorf("write audit entry: %w", err)
	}
	for _, q := range rec.Quarantined {
		entry = base
		entry.Action = "fragment.quarantined"
		entry.FragmentID = q.FragmentID
		entry.Reasons = q.Reasons
		entry.Original = q.Original
		if err := enc.Encode(entry); err != nil {
			return fmt.Errorf("write audit entry: %w", err)
		}
	}
	return nil
}

// ListRecords reads every JSON record in the store directory.
func (s *Store) ListRecords() ([]*Record, error) {
	matches, err := filepath.Glob(filepath.Join(s.Dir, "*.record.json"))
	if err != nil {
		return nil, err
	}
	records := make([]*Record, 0, len(matches))
	for _, path := range matches {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var rec Record
		if err := json.Unmarshal(data, &rec); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		records = append(records, &rec)
	}
	return records, nil
}

// ReadAudit parses the JSONL audit log.
func (s *Store) ReadAudit() ([]map[string]any, error) {
	data, err := os.ReadFile(s.AuditPath())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	for dec.More() {
		var entry map[string]any
		if err := dec.Decode(&entry); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}
