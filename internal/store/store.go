package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"capacityq/internal/model"
)

// Snapshot is the on-disk JSON representation. Wait positions and
// starvation detection survive a process restart through this file; the
// scheduler recomputes live budget state (semaphores) at boot.
type Snapshot struct {
	Version     int                          `json:"version"`
	SavedAt     string                       `json:"savedAt"`
	Jobs        []model.Job                  `json:"jobs"`
	Starvations []model.StarvationEvent      `json:"starvations"`
	Usage       map[string]model.TenantUsage `json:"usage"`
	MockRunning bool                         `json:"mockRunning"`
}

type Store struct {
	path string
}

func New(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return &Store{path: filepath.Join(dataDir, "queue-state.json")}, nil
}

func (s *Store) Path() string { return s.path }

// Save writes to a temp file and renames it into place so readers never
// observe a partially written JSON document.
func (s *Store) Save(snap Snapshot) error {
	snap.Version = 1
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, "queue-state-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, s.path)
}

func (s *Store) Load() (Snapshot, error) {
	var snap Snapshot
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Snapshot{Usage: map[string]model.TenantUsage{}}, nil
		}
		return snap, err
	}
	if err := json.Unmarshal(data, &snap); err != nil {
		return snap, err
	}
	if snap.Usage == nil {
		snap.Usage = map[string]model.TenantUsage{}
	}
	return snap, nil
}
