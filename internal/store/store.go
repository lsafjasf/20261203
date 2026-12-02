package store

import (
	"encoding/json"
	"os"
	"path/filepath"

	"mockcontract/internal/contract"
	"mockcontract/internal/generator"
)

// Store persists fixtures, snapshots and reconciliation state as JSON files.
type Store struct {
	Root   string
	WebDir string
}

// WebRoot returns the directory holding the native preview page.
func (s *Store) WebRoot() string {
	if s.WebDir != "" {
		return s.WebDir
	}
	return "web"
}

// Entry is the indexed metadata for one persisted fixture.
type Entry struct {
	ID            string              `json:"id"`
	Method        string              `json:"method"`
	Path          string              `json:"path"`
	Status        int                 `json:"status"`
	Kind          string              `json:"kind"`
	Fingerprint   string              `json:"fingerprint"`
	Provenance    contract.Provenance `json:"provenance"`
	Manual        bool                `json:"manual"`
	Invalid       bool                `json:"invalid"`
	InvalidReason string              `json:"invalidReason,omitempty"`
	FixtureFile   string              `json:"fixtureFile"`
}

// Snapshot captures one point-in-time version of a fixture.
type Snapshot struct {
	ID        string            `json:"id"`
	Sequence  int               `json:"sequence"`
	Reason    string            `json:"reason"`
	Timestamp string            `json:"timestamp"`
	Entry     Entry             `json:"entry"`
	Fixture   generator.Fixture `json:"fixture"`
}

// Conflict records a manual fixture that was invalidated and retained.
type Conflict struct {
	ID             string `json:"id"`
	Reason         string `json:"reason"`
	DetectedAt     string `json:"detectedAt"`
	BackupFile     string `json:"backupFile"`
	SnapshotFile   string `json:"snapshotFile"`
	OldFingerprint string `json:"oldFingerprint"`
	NewFingerprint string `json:"newFingerprint"`
}

// State is the reconciliation index written to state/index.json.
type State struct {
	Contract  contract.Provenance `json:"contract"`
	Entries   []Entry             `json:"entries"`
	Conflicts []Conflict          `json:"conflicts"`
}

func Open(root string) (*Store, error) {
	for _, dir := range []string{
		filepath.Join(root, "fixtures"),
		filepath.Join(root, "snapshots"),
		filepath.Join(root, "state"),
		filepath.Join(root, "conflicts"),
		filepath.Join(root, "contracts"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	return &Store{Root: root}, nil
}

func (s *Store) statePath() string    { return filepath.Join(s.Root, "state", "index.json") }
func (s *Store) contractPath() string { return filepath.Join(s.Root, "contracts", "contract.json") }

// LoadState reads the reconciliation index, returning an empty state if absent.
func (s *Store) LoadState() (*State, error) {
	raw, err := os.ReadFile(s.statePath())
	if os.IsNotExist(err) {
		return &State{}, nil
	}
	if err != nil {
		return nil, err
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func writeJSON(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
