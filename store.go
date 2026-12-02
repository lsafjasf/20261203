package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const (
	candidatesFile   = "candidates.json"
	withdrawalsFile  = "withdrawals.json"
	distributionFile = "source-distribution.json"
	snapshotFile     = "evaluation-snapshot.json"
)

type Store struct {
	mu           sync.Mutex
	dir          string
	Samples      []FeedbackSample
	Withdrawals  []Withdrawal
	Distribution SourceDistribution
	Snapshot     EvaluationSnapshot
}

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	store := &Store{
		dir: dir,
		Distribution: SourceDistribution{
			SchemaVersion: "source-distribution/v1",
			UpdatedAt:     now,
			Sources:       make(map[string]SourceStats),
		},
		Snapshot: EvaluationSnapshot{
			SchemaVersion:  SnapshotSchema,
			SnapshotID:     "snap_init",
			Version:        0,
			GeneratedAt:    now,
			Samples:        []SnapshotSample{},
			InvalidatedIDs: []string{},
		},
	}

	if err := loadJSON(filepath.Join(dir, candidatesFile), &store.Samples); err != nil {
		return nil, err
	}
	if err := loadJSON(filepath.Join(dir, withdrawalsFile), &store.Withdrawals); err != nil {
		return nil, err
	}
	if err := loadJSON(filepath.Join(dir, distributionFile), &store.Distribution); err != nil {
		return nil, err
	}
	if err := loadJSON(filepath.Join(dir, snapshotFile), &store.Snapshot); err != nil {
		return nil, err
	}
	if store.Distribution.Sources == nil {
		store.Distribution.Sources = make(map[string]SourceStats)
	}
	if store.Snapshot.Samples == nil {
		store.Snapshot.Samples = []SnapshotSample{}
	}
	if store.Snapshot.InvalidatedIDs == nil {
		store.Snapshot.InvalidatedIDs = []string{}
	}
	if store.Withdrawals == nil {
		store.Withdrawals = []Withdrawal{}
	}
	return store, nil
}

func (s *Store) Path(name string) string {
	return filepath.Join(s.dir, name)
}

func (s *Store) PersistAll() error {
	if err := writeJSONAtomic(s.Path(candidatesFile), s.Samples); err != nil {
		return err
	}
	if err := writeJSONAtomic(s.Path(withdrawalsFile), s.Withdrawals); err != nil {
		return err
	}
	if err := writeJSONAtomic(s.Path(distributionFile), s.Distribution); err != nil {
		return err
	}
	return writeJSONAtomic(s.Path(snapshotFile), s.Snapshot)
}

func loadJSON(path string, destination any) error {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, destination)
}

func writeJSONAtomic(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	directory := filepath.Dir(path)
	temp, err := os.CreateTemp(directory, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}

func sortSamples(samples []FeedbackSample) {
	sort.SliceStable(samples, func(i, j int) bool {
		return samples[i].CreatedAt.After(samples[j].CreatedAt)
	})
}
