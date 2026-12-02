package retro

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type FileStore struct {
	mu    sync.RWMutex
	path  string
	state State
	now   func() time.Time
}

func OpenFileStore(path string) (*FileStore, error) {
	return OpenFileStoreWithClock(path, time.Now)
}

func OpenFileStoreWithClock(path string, now func() time.Time) (*FileStore, error) {
	if path == "" {
		return nil, errors.New("data path is required")
	}
	store := &FileStore{path: path, now: now}
	content, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(content, &store.state); err != nil {
			return nil, fmt.Errorf("read retrospective JSON: %w", err)
		}
		if store.state.SchemaVersion != SchemaVersion {
			return nil, fmt.Errorf("unsupported schema version %d", store.state.SchemaVersion)
		}
	case errors.Is(err, os.ErrNotExist):
		store.state = SeedState(now())
		if err := store.persistLocked(); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("open retrospective JSON: %w", err)
	}
	return store, nil
}

func (s *FileStore) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneState(s.state)
}

func (s *FileStore) Mutate(apply func(*State) error) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	before := cloneState(s.state)
	if err := apply(&s.state); err != nil {
		s.state = before
		return cloneState(before), err
	}
	s.state.Revision++
	s.state.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	if err := s.persistLocked(); err != nil {
		s.state = before
		return cloneState(before), err
	}
	return cloneState(s.state), nil
}

func (s *FileStore) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	content, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode retrospective JSON: %w", err)
	}
	content = append(content, '\n')
	temp, err := os.CreateTemp(filepath.Dir(s.path), ".retrospective-*.json")
	if err != nil {
		return fmt.Errorf("create temporary JSON: %w", err)
	}
	tempPath := temp.Name()
	defer func() { _ = os.Remove(tempPath) }()
	if _, err := temp.Write(content); err != nil {
		_ = temp.Close()
		return fmt.Errorf("write temporary JSON: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("sync temporary JSON: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temporary JSON: %w", err)
	}
	if err := os.Chmod(tempPath, 0o644); err != nil {
		return fmt.Errorf("chmod temporary JSON: %w", err)
	}
	if err := os.Rename(tempPath, s.path); err != nil {
		return fmt.Errorf("replace retrospective JSON: %w", err)
	}
	return nil
}

func cloneState(state State) State {
	content, err := json.Marshal(state)
	if err != nil {
		panic("clone retrospective state: " + err.Error())
	}
	var cloned State
	if err := json.Unmarshal(content, &cloned); err != nil {
		panic("clone retrospective state: " + err.Error())
	}
	return cloned
}
