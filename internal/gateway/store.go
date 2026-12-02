package gateway

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"modelgateway/internal/model"
)

const (
	recordsDirName = "records"
	manualFileName = "manual_queue.json"
)

// Store persists original errors, degradation chains and disposition records
// as JSON files on disk. All writes are fsync-safe and guarded by a mutex so
// concurrent requests never interleave within a file.
type Store struct {
	root string
	mu   sync.Mutex
}

// NewStore opens (creating if needed) the on-disk store beneath dataDir.
func NewStore(dataDir string) (*Store, error) {
	recordsRoot := filepath.Join(dataDir, recordsDirName)
	if err := os.MkdirAll(recordsRoot, 0o755); err != nil {
		return nil, fmt.Errorf("create record directory: %w", err)
	}
	store := &Store{root: dataDir}
	if err := store.ensureManualFile(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) recordsDir() string {
	return filepath.Join(s.root, recordsDirName)
}

func (s *Store) manualPath() string {
	return filepath.Join(s.root, manualFileName)
}

// RecordPath is the deterministic file name used for one request record.
func (s *Store) RecordPath(requestID string) string {
	return filepath.Join(s.recordsDir(), requestID+".json")
}

// WriteRecord atomically replaces the request's JSON record via a temp file.
func (s *Store) WriteRecord(record *model.Record) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	payload, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode record: %w", err)
	}

	target := s.RecordPath(record.Request.ID)
	tmp, err := os.CreateTemp(s.recordsDir(), ".tmp-*")
	if err != nil {
		return "", fmt.Errorf("create temp record: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	return target, nil
}

// ListRecords returns record file paths sorted by modification time, newest
// first, for the operations console.
func (s *Store) ListRecords() ([]string, error) {
	entries, err := os.ReadDir(s.recordsDir())
	if err != nil {
		return nil, err
	}
	type candidate struct {
		path string
		mod  time.Time
	}
	var items []candidate
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		items = append(items, candidate{
			path: filepath.Join(s.recordsDir(), entry.Name()),
			mod:  info.ModTime(),
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].mod.After(items[j].mod) })
	paths := make([]string, 0, len(items))
	for _, item := range items {
		paths = append(paths, item.path)
	}
	return paths, nil
}

// ReadRecord loads one record by request id.
func (s *Store) ReadRecord(requestID string) (*model.Record, error) {
	raw, err := os.ReadFile(s.RecordPath(requestID))
	if err != nil {
		return nil, err
	}
	var record model.Record
	if err := json.Unmarshal(raw, &record); err != nil {
		return nil, err
	}
	return &record, nil
}
