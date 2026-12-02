// Package store persists manifests, immutable run records, rollback points
// and releases as plain JSON files. Writes are atomic and every verdict is
// append-only: threshold changes and rollbacks never rewrite history.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"configregression/internal/engine"
	"configregression/internal/manifest"
)

// Errors surfaced when stale or invalid results are requested for reuse.
var (
	ErrRunNotFound     = errors.New("store: run record not found")
	ErrRunInvalidated  = errors.New("store: run was invalidated by rollback and cannot be reused")
	ErrNoReusableRun   = errors.New("store: no valid run for this fingerprint in the current release epoch")
	ErrReleaseNotFound = errors.New("store: release not found")
)

// RollbackPoint marks a configuration a release can return to.
type RollbackPoint struct {
	ID                string    `json:"id"`
	ScenarioID        string    `json:"scenarioId"`
	AffectedScenarios []string  `json:"affectedScenarios"`
	Fingerprint       string    `json:"fingerprint"`
	Epoch             int       `json:"epoch"`
	BaselineEpoch     int       `json:"baselineEpoch"`
	Note              string    `json:"note"`
	CreatedAt         time.Time `json:"createdAt"`
}

// Release tracks a published configuration epoch.
type Release struct {
	ID           string    `json:"id"`
	ScenarioID   string    `json:"scenarioId"`
	Epoch        int       `json:"epoch"`
	Fingerprint  string    `json:"fingerprint"`
	RunID        string    `json:"runId"`
	ReusedResult bool      `json:"reusedResult"`
	PublishedAt  time.Time `json:"publishedAt"`
	Active       bool      `json:"active"`
}

type stateFile struct {
	Epoch          int               `json:"epoch"`
	RollbackPoints []RollbackPoint   `json:"rollbackPoints"`
	Releases       []Release         `json:"releases"`
	RunStatus      map[string]string `json:"runStatus"`
}

// Store is a directory-backed JSON store.
type Store struct {
	root string
}

// New opens (or initializes) a store rooted at dir.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "runs"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "manifests"), 0o755); err != nil {
		return nil, err
	}
	store := &Store{root: dir}
	if _, err := os.Stat(store.statePath()); os.IsNotExist(err) {
		if err := store.writeState(stateFile{Epoch: 1, RunStatus: map[string]string{}}); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func (s *Store) statePath() string { return filepath.Join(s.root, "state.json") }

func (s *Store) listRunFiles() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, "runs"))
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".json" {
			ids = append(ids, entry.Name()[:len(entry.Name())-len(".json")])
		}
	}
	sort.Strings(ids)
	return ids, nil
}

func (s *Store) readState() (stateFile, error) {
	raw, err := os.ReadFile(s.statePath())
	if err != nil {
		return stateFile{}, err
	}
	var state stateFile
	if err := json.Unmarshal(raw, &state); err != nil {
		return stateFile{}, err
	}
	if state.RunStatus == nil {
		state.RunStatus = map[string]string{}
	}
	return state, nil
}

func (s *Store) writeState(state stateFile) error {
	return writeJSONAtomic(s.statePath(), state)
}

func writeJSONAtomic(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// SaveManifest stores a frozen manifest and returns its file path.
func (s *Store) SaveManifest(man *manifest.Manifest) (string, error) {
	if err := man.Validate(); err != nil {
		return "", err
	}
	path := filepath.Join(s.root, "manifests", man.ScenarioID+".json")
	if err := writeJSONAtomic(path, man); err != nil {
		return "", err
	}
	return path, nil
}

// LoadManifest reads a frozen manifest.
func (s *Store) LoadManifest(scenarioID string) (*manifest.Manifest, error) {
	raw, err := os.ReadFile(filepath.Join(s.root, "manifests", scenarioID+".json"))
	if err != nil {
		return nil, err
	}
	var man manifest.Manifest
	if err := json.Unmarshal(raw, &man); err != nil {
		return nil, err
	}
	return &man, nil
}

// ListScenarios returns every scenario id with a stored manifest, sorted.
func (s *Store) ListScenarios() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, "manifests"))
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".json" {
			ids = append(ids, entry.Name()[:len(entry.Name())-len(".json")])
		}
	}
	sort.Strings(ids)
	return ids, nil
}

// SaveRun appends an immutable run record and indexes its validity status.
func (s *Store) SaveRun(record *engine.RunRecord) error {
	state, err := s.readState()
	if err != nil {
		return err
	}
	path := filepath.Join(s.root, "runs", record.ID+".json")
	if err := writeJSONAtomic(path, record); err != nil {
		return err
	}
	state.RunStatus[record.ID] = record.Status
	return s.writeState(state)
}

// GetRun loads a run record and reflects the current validity status.
func (s *Store) GetRun(runID string) (*engine.RunRecord, error) {
	raw, err := os.ReadFile(filepath.Join(s.root, "runs", runID+".json"))
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrRunNotFound, runID)
	}
	var record engine.RunRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return nil, err
	}
	state, err := s.readState()
	if err != nil {
		return nil, err
	}
	if status, ok := state.RunStatus[runID]; ok {
		record.Status = status
	}
	return &record, nil
}

// ListRuns returns all run records for a scenario, newest first.
func (s *Store) ListRuns(scenarioID string) ([]*engine.RunRecord, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, "runs"))
	if err != nil {
		return nil, err
	}
	state, err := s.readState()
	if err != nil {
		return nil, err
	}
	records := make([]*engine.RunRecord, 0)
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(s.root, "runs", entry.Name()))
		if err != nil {
			return nil, err
		}
		var record engine.RunRecord
		if err := json.Unmarshal(raw, &record); err != nil {
			return nil, err
		}
		if record.ScenarioID != scenarioID {
			continue
		}
		if status, ok := state.RunStatus[record.ID]; ok {
			record.Status = status
		}
		records = append(records, &record)
	}
	sort.Slice(records, func(i, j int) bool {
		return records[i].CreatedAt.After(records[j].CreatedAt)
	})
	return records, nil
}
