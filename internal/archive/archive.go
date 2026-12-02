// Package archive persists plan hashes and execution results to a JSON file.
//
// The archive is a single JSON array of records. Appends are serialized with
// a mutex and written atomically (temp file + rename), so concurrent writers
// never corrupt the file and readers always observe a complete document.
package archive

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"toolconfirm/internal/plan"
)

// Kind classifies an archived record.
type Kind string

const (
	KindPlan     Kind = "plan"
	KindApproved Kind = "approved"
	KindRejected Kind = "rejected"
	KindExpired  Kind = "expired"
	KindResult   Kind = "result"
)

// Record is one archived event: a plan hash lifecycle entry or an execution
// result. Result is populated only for Kind == KindResult.
type Record struct {
	Kind           Kind           `json:"kind"`
	At             time.Time      `json:"at"`
	ConfirmationID string         `json:"confirmationId"`
	PlanHash       string         `json:"planHash"`
	Version        string         `json:"version"`
	Tool           string         `json:"tool"`
	ExpiresAt      time.Time      `json:"expiresAt"`
	Scope          plan.Scope     `json:"scope"`
	Approved       bool           `json:"approved,omitempty"`
	Result         map[string]any `json:"result,omitempty"`
}

// File is a mutex-protected JSON archive.
type File struct {
	path string
	mu   sync.Mutex
}

// Open creates the archive at path, creating parent directories and an empty
// JSON array when the file does not exist yet.
func Open(path string) (*File, error) {
	if path == "" {
		return nil, fmt.Errorf("archive: empty path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("archive: create directory: %w", err)
	}
	f := &File{path: path}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := f.writeAll(nil); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, fmt.Errorf("archive: stat: %w", err)
	}
	return f, nil
}

// Append adds a record and rewrites the JSON document atomically.
func (f *File) Append(_ context.Context, rec Record) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	records, err := f.readLocked()
	if err != nil {
		return err
	}
	records = append(records, rec)
	return f.writeAllLocked(records)
}

// Read returns all archived records.
func (f *File) Read() ([]Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.readLocked()
}

// Path returns the archive file location.
func (f *File) Path() string {
	return f.path
}

func (f *File) readLocked() ([]Record, error) {
	raw, err := os.ReadFile(f.path)
	if err != nil {
		return nil, fmt.Errorf("archive: read: %w", err)
	}
	var records []Record
	if len(raw) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, fmt.Errorf("archive: decode: %w", err)
	}
	return records, nil
}

func (f *File) writeAll(records []Record) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.writeAllLocked(records)
}

func (f *File) writeAllLocked(records []Record) error {
	if records == nil {
		records = []Record{}
	}
	raw, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return fmt.Errorf("archive: encode: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(f.path)
	tmp, err := os.CreateTemp(dir, ".archive-*.tmp")
	if err != nil {
		return fmt.Errorf("archive: temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("archive: write temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("archive: sync temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("archive: close temp: %w", err)
	}
	if err := os.Rename(tmpName, f.path); err != nil {
		return fmt.Errorf("archive: rename: %w", err)
	}
	return nil
}
