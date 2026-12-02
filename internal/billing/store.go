package billing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store persists late usage and reconciliation diff snapshots as JSON files.
type Store struct {
	mu  sync.Mutex
	dir string
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "snapshots"), 0o755); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) lateUsagePath() string { return filepath.Join(s.dir, "late_usage.json") }

// AppendLateUsage appends a late-usage entry to data/late_usage.json.
func (s *Store) AppendLateUsage(e Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var entries []Entry
	if data, err := os.ReadFile(s.lateUsagePath()); err == nil {
		if err := json.Unmarshal(data, &entries); err != nil {
			return fmt.Errorf("read late usage: %w", err)
		}
	}
	entries = append(entries, e)
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.lateUsagePath(), data, 0o644)
}

// LateUsage loads all persisted late-usage entries.
func (s *Store) LateUsage() ([]Entry, error) {
	data, err := os.ReadFile(s.lateUsagePath())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// SaveSnapshot writes a reconciliation diff snapshot to
// data/snapshots/diff-<date>-<ts>.json and returns the path.
func (s *Store) SaveSnapshot(report *ReconcileReport) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := fmt.Sprintf("diff-%s-%d.json", report.Date, time.Now().Unix())
	path := filepath.Join(s.dir, "snapshots", name)
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// Snapshots lists saved diff snapshot file names, newest first.
func (s *Store) Snapshots() ([]string, error) {
	dirEntries, err := os.ReadDir(filepath.Join(s.dir, "snapshots"))
	if err != nil {
		return nil, err
	}
	var names []string
	for i := len(dirEntries) - 1; i >= 0; i-- {
		if !dirEntries[i].IsDir() {
			names = append(names, dirEntries[i].Name())
		}
	}
	return names, nil
}
