// Package store persists summaries, reviews and file mapping as JSON
// documents. Every write is atomic (temp file + rename), and summary
// rewrites only happen for files that were analyzed successfully, so a
// partial failure can never erase completed results.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"codesum/internal/model"
)

var (
	stateFile   = "state.json"
	reviewFile  = "reviews.json"
	summaryDir  = "summaries"
	errNotFound = errors.New("record not found")
)

// Store is the on-disk persistence layer guarded by one mutex.
type Store struct {
	root string
	mu   sync.Mutex
}

// Root returns the data directory managed by this store.
func (s *Store) Root() string {
	return s.root
}

// Open ensures the data directory exists and loads state.
func Open(root string) (*Store, *model.State, error) {
	if err := os.MkdirAll(filepath.Join(root, summaryDir), 0o755); err != nil {
		return nil, nil, fmt.Errorf("create data dir: %w", err)
	}
	s := &Store{root: root}
	state, err := s.loadState()
	if err != nil {
		return nil, nil, err
	}
	if state.Files == nil {
		state.Files = map[string]*model.FileRecord{}
	}
	if state.PathIndex == nil {
		state.PathIndex = map[string]string{}
	}
	if state.Commits == nil {
		state.Commits = map[string]*model.CommitRecord{}
	}
	return s, state, nil
}

func (s *Store) loadState() (*model.State, error) {
	path := filepath.Join(s.root, stateFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &model.State{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	var state model.State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("decode state: %w", err)
	}
	return &state, nil
}

// SaveState atomically rewrites state.json.
func (s *Store) SaveState(state *model.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state.UpdatedAt = time.Now().UTC()
	return writeJSON(filepath.Join(s.root, stateFile), state)
}

// SaveSummary writes one summary document, keyed by its stable file id.
func (s *Store) SaveSummary(summary *model.FileSummary) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.root, summaryDir, summary.FileID+".json")
	return writeJSON(path, summary)
}

// LoadSummary reads a single summary; a missing file is an error so the
// caller can keep the previous result untouched.
func (s *Store) LoadSummary(fileID string) (*model.FileSummary, error) {
	data, err := os.ReadFile(filepath.Join(s.root, summaryDir, fileID+".json"))
	if err != nil {
		return nil, err
	}
	var summary model.FileSummary
	if err := json.Unmarshal(data, &summary); err != nil {
		return nil, err
	}
	return &summary, nil
}

// ListSummaries returns every successfully stored summary.
func (s *Store) ListSummaries() ([]*model.FileSummary, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, summaryDir))
	if err != nil {
		return nil, err
	}
	var out []*model.FileSummary
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.root, summaryDir, entry.Name()))
		if err != nil {
			continue
		}
		var summary model.FileSummary
		if err := json.Unmarshal(data, &summary); err != nil {
			continue
		}
		out = append(out, &summary)
	}
	return out, nil
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("commit %s: %w", path, err)
	}
	return nil
}
