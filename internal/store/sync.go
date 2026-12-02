package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"mockcontract/internal/contract"
	"mockcontract/internal/fingerprint"
	"mockcontract/internal/generator"
)

// SyncReport summarizes what a reconciliation pass changed.
type SyncReport struct {
	Generated []string `json:"generated"`
	Reused    []string `json:"reused"`
	Invalid   []string `json:"invalid"`
	Conflicts []string `json:"conflicts"`
	Snapshots []string `json:"snapshots"`
}

// Sync reconciles stored fixtures against the current contract:
// unchanged fixtures (including manual ones) are reused, structural changes
// invalidate old fixtures, and every change is appended as a version snapshot.
func (s *Store) Sync(c *contract.Contract, prov contract.Provenance) (*SyncReport, error) {
	st, err := s.LoadState()
	if err != nil {
		return nil, err
	}
	prior := map[string]Entry{}
	for _, e := range st.Entries {
		prior[e.ID] = e
	}

	report := &SyncReport{}
	next := make([]Entry, 0)
	conflicts := append([]Conflict(nil), st.Conflicts...)

	for ri := range c.Resources {
		res := &c.Resources[ri]
		for _, resp := range res.Responses {
			id := fixtureID(res.Method, res.Path, resp.Status)
			fp := fingerprint.Of(res, &resp)
			old, existed := prior[id]

			if existed && old.Fingerprint == fp && !old.Invalid {
				report.Reused = append(report.Reused, id)
				next = append(next, old)
				continue
			}

			fixture := generator.Generate(fp, res, &resp, prov)
			reason := "created"
			if existed {
				reason = "invalidated:" + describeChange(old, fp)
				if old.Manual {
					conflict, err := s.preserveManual(id, reason, old, fp)
					if err != nil {
						return nil, err
					}
					conflicts = append(conflicts, conflict)
					report.Conflicts = append(report.Conflicts, id)
				}
				report.Invalid = append(report.Invalid, id)
			}

			file := s.fixturePath(id)
			if err := writeJSON(file, fixture); err != nil {
				return nil, err
			}
			entry := Entry{
				ID: id, Method: res.Method, Path: res.Path, Status: resp.Status,
				Kind: resp.Kind, Fingerprint: fp, Provenance: prov,
				FixtureFile: relPath(s.Root, file),
			}
			snapFile, err := s.appendSnapshot(reason, entry, fixture)
			if err != nil {
				return nil, err
			}
			report.Snapshots = append(report.Snapshots, snapFile)
			if !existed {
				report.Generated = append(report.Generated, id)
			}
			next = append(next, entry)
		}
	}

	for id, old := range prior {
		if !containsEntry(next, id) {
			reason := "invalidated:status-or-endpoint-removed"
			if old.Manual {
				conflict, err := s.preserveManual(id, reason, old, "")
				if err != nil {
					return nil, err
				}
				conflicts = append(conflicts, conflict)
				report.Conflicts = append(report.Conflicts, id)
			} else if err := os.Remove(filepath.Join(s.Root, old.FixtureFile)); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			report.Invalid = append(report.Invalid, id)
		}
	}

	sort.Slice(next, func(i, j int) bool { return next[i].ID < next[j].ID })
	sort.Slice(conflicts, func(i, j int) bool {
		return conflicts[i].DetectedAt < conflicts[j].DetectedAt
	})
	newState := &State{Contract: prov, Entries: next, Conflicts: conflicts}
	if err := writeJSON(s.statePath(), newState); err != nil {
		return nil, err
	}
	if err := s.copyContract(prov); err != nil {
		return nil, err
	}
	return report, nil
}

func (s *Store) preserveManual(id, reason string, old Entry, newFP string) (Conflict, error) {
	src := filepath.Join(s.Root, old.FixtureFile)
	backupDir := filepath.Join(s.Root, "conflicts", hashName(id))
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return Conflict{}, err
	}
	backup := filepath.Join(backupDir, "manual-fixture.json")
	raw, err := os.ReadFile(src)
	if err != nil {
		return Conflict{}, err
	}
	if err := os.WriteFile(backup, raw, 0o644); err != nil {
		return Conflict{}, err
	}
	var fixture generator.Fixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		return Conflict{}, err
	}
	snapFile, err := s.appendSnapshot(reason+":manual-retained", old, fixture)
	if err != nil {
		return Conflict{}, err
	}
	return Conflict{
		ID: id, Reason: reason, DetectedAt: time.Now().UTC().Format(time.RFC3339),
		BackupFile: relPath(s.Root, backup), SnapshotFile: snapFile,
		OldFingerprint: old.Fingerprint, NewFingerprint: newFP,
	}, nil
}

func (s *Store) appendSnapshot(reason string, entry Entry, fixture generator.Fixture) (string, error) {
	seq, err := s.nextSequence(entry.ID)
	if err != nil {
		return "", err
	}
	snap := Snapshot{
		ID: entry.ID, Sequence: seq, Reason: reason,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Entry:     entry, Fixture: fixture,
	}
	file := filepath.Join(s.Root, "snapshots", hashName(entry.ID),
		fmt.Sprintf("v%03d.json", seq))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return "", err
	}
	if err := writeJSON(file, snap); err != nil {
		return "", err
	}
	return relPath(s.Root, file), nil
}

func (s *Store) nextSequence(id string) (int, error) {
	dir := filepath.Join(s.Root, "snapshots", hashName(id))
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return 1, nil
	}
	if err != nil {
		return 0, err
	}
	maxSeq := 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "v") || !strings.HasSuffix(name, ".json") {
			continue
		}
		if seq, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, "v"), ".json")); err == nil && seq > maxSeq {
			maxSeq = seq
		}
	}
	return maxSeq + 1, nil
}

func (s *Store) copyContract(prov contract.Provenance) error {
	raw, err := os.ReadFile(prov.SourcePath)
	if err != nil {
		return err
	}
	return os.WriteFile(s.contractPath(), raw, 0o644)
}

func (s *Store) fixturePath(id string) string {
	return filepath.Join(s.Root, "fixtures", hashName(id)+".json")
}

func describeChange(old Entry, newFP string) string {
	if old.Fingerprint == newFP {
		return "unknown"
	}
	return "schema-status-or-related-changed"
}

func containsEntry(entries []Entry, id string) bool {
	for _, e := range entries {
		if e.ID == id {
			return true
		}
	}
	return false
}

func fixtureID(method, path string, status int) string {
	return method + " " + path + " -> " + fmt.Sprintf("%d", status)
}

func hashName(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])[:16]
}

func relPath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return strings.ReplaceAll(rel, string(os.PathSeparator), "/")
}
