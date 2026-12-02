package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"logcluster/internal/model"
)

const (
	RawLogsFile      = "raw_logs.json"
	FingerprintsFile = "fingerprints.json"
	ManualMergesFile = "manual_merges.json"
	dataVersion      = 1
)

type Snapshot struct {
	Events       []model.Event
	Fingerprints []model.FingerprintRecord
	Merges       []model.MergeRecord
}

type Store struct {
	dir string
}

type eventsDocument struct {
	Version int           `json:"version"`
	Events  []model.Event `json:"events"`
}

type fingerprintsDocument struct {
	Version      int                       `json:"version"`
	Fingerprints []model.FingerprintRecord `json:"fingerprints"`
}

type mergesDocument struct {
	Version int                 `json:"version"`
	Merges  []model.MergeRecord `json:"merges"`
}

func Open(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("data directory is required")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	return &Store{dir: dir}, nil
}

func (s *Store) Dir() string {
	return s.dir
}

func (s *Store) Load() (Snapshot, error) {
	var snapshot Snapshot
	if err := readDocument(filepath.Join(s.dir, RawLogsFile), &snapshot.Events, "events"); err != nil {
		return Snapshot{}, err
	}
	if err := readDocument(filepath.Join(s.dir, FingerprintsFile), &snapshot.Fingerprints, "fingerprints"); err != nil {
		return Snapshot{}, err
	}
	if err := readDocument(filepath.Join(s.dir, ManualMergesFile), &snapshot.Merges, "merges"); err != nil {
		return Snapshot{}, err
	}
	return snapshot, nil
}

func (s *Store) Save(snapshot Snapshot) error {
	documents := []struct {
		name  string
		value any
	}{
		{RawLogsFile, eventsDocument{Version: dataVersion, Events: nonNil(snapshot.Events)}},
		{FingerprintsFile, fingerprintsDocument{Version: dataVersion, Fingerprints: nonNil(snapshot.Fingerprints)}},
		{ManualMergesFile, mergesDocument{Version: dataVersion, Merges: nonNil(snapshot.Merges)}},
	}
	for _, document := range documents {
		if err := writeJSONAtomic(filepath.Join(s.dir, document.name), document.value); err != nil {
			return err
		}
	}
	return nil
}

func readDocument(path string, target any, field string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(data, &envelope); err == nil {
		raw, ok := envelope[field]
		if !ok {
			return fmt.Errorf("%s: missing %q field", filepath.Base(path), field)
		}
		if err := json.Unmarshal(raw, target); err != nil {
			return fmt.Errorf("decode %s: %w", filepath.Base(path), err)
		}
		return nil
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}
	return nil
}

func writeJSONAtomic(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", filepath.Base(path), err)
	}
	data = append(data, '\n')
	file, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp %s: %w", filepath.Base(path), err)
	}
	tempName := file.Name()
	defer os.Remove(tempName)
	if _, err := file.Write(data); err != nil {
		file.Close()
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return fmt.Errorf("sync %s: %w", filepath.Base(path), err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close %s: %w", filepath.Base(path), err)
	}
	if err := os.Chmod(tempName, 0o644); err != nil {
		return fmt.Errorf("chmod %s: %w", filepath.Base(path), err)
	}
	if err := os.Rename(tempName, path); err != nil {
		return fmt.Errorf("replace %s: %w", filepath.Base(path), err)
	}
	return nil
}

func nonNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}
