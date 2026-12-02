package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	ErrDraftNotFound    = errors.New("draft not found")
	ErrApprovalExists   = errors.New("approval already exists")
	validResourceIDExpr = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
)

type Store struct {
	Root string
}

func NewStore(root string) (*Store, error) {
	if root == "" {
		return nil, errors.New("data directory is required")
	}
	store := &Store{Root: root}
	for _, dir := range []string{"drafts", "sources", "snapshots", "approvals"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			return nil, fmt.Errorf("create data directory: %w", err)
		}
	}
	return store, nil
}

func ValidResourceID(id string) bool {
	return validResourceIDExpr.MatchString(id)
}

func (s *Store) draftPath(id string) string {
	return filepath.Join(s.Root, "drafts", id+".json")
}

func (s *Store) sourcePath(id string) string {
	return filepath.Join(s.Root, "sources", id+".json")
}

func (s *Store) snapshotDir(id string) string {
	return filepath.Join(s.Root, "snapshots", id)
}

func (s *Store) approvalPath(id string) string {
	return filepath.Join(s.Root, "approvals", id+".json")
}

func readJSON(path string, dst any) error {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return os.ErrNotExist
	}
	if err != nil {
		return err
	}
	defer file.Close()
	decoder := json.NewDecoder(io.LimitReader(file, 16<<20))
	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}
	return nil
}

func writeJSONAtomic(path string, value any, exclusive bool) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if exclusive {
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			return os.ErrExist
		}
		if err != nil {
			return err
		}
		if _, err := file.Write(data); err != nil {
			file.Close()
			return err
		}
		if err := file.Sync(); err != nil {
			file.Close()
			return err
		}
		return file.Close()
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tempName := file.Name()
	defer os.Remove(tempName)
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}

func (s *Store) CreateDraft(draft *Draft) error {
	if !ValidResourceID(draft.ID) {
		return errors.New("invalid draft id")
	}
	return writeJSONAtomic(s.draftPath(draft.ID), draft, true)
}

func (s *Store) SaveDraft(draft *Draft) error {
	return writeJSONAtomic(s.draftPath(draft.ID), draft, false)
}

func (s *Store) LoadDraft(id string) (*Draft, error) {
	if !ValidResourceID(id) {
		return nil, ErrDraftNotFound
	}
	var draft Draft
	if err := readJSON(s.draftPath(id), &draft); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrDraftNotFound
		}
		return nil, err
	}
	if draft.Fields == nil {
		draft.Fields = make(map[string]*FieldState)
	}
	return &draft, nil
}

func (s *Store) ListDrafts() ([]*Draft, error) {
	entries, err := os.ReadDir(filepath.Join(s.Root, "drafts"))
	if err != nil {
		return nil, err
	}
	drafts := make([]*Draft, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		draft, err := s.LoadDraft(id)
		if err != nil {
			return nil, err
		}
		drafts = append(drafts, draft)
	}
	sort.Slice(drafts, func(i, j int) bool {
		return drafts[i].UpdatedAt.After(drafts[j].UpdatedAt)
	})
	return drafts, nil
}

func (s *Store) LoadSources(id string) (*SourceFile, error) {
	sources := &SourceFile{DraftID: id}
	err := readJSON(s.sourcePath(id), sources)
	if errors.Is(err, os.ErrNotExist) {
		return sources, nil
	}
	if err != nil {
		return nil, err
	}
	if sources.Versions == nil {
		sources.Versions = []SourceVersion{}
	}
	return sources, nil
}

func (s *Store) SaveSources(sources *SourceFile) error {
	return writeJSONAtomic(s.sourcePath(sources.DraftID), sources, false)
}

func (s *Store) SaveSnapshot(snapshot *Snapshot) error {
	if !ValidResourceID(snapshot.DraftID) {
		return errors.New("invalid snapshot draft id")
	}
	path := filepath.Join(s.snapshotDir(snapshot.DraftID), fmt.Sprintf("%010d.json", snapshot.Version))
	return writeJSONAtomic(path, snapshot, false)
}

func (s *Store) LoadSnapshot(id string, version int64) (*Snapshot, error) {
	var snapshot Snapshot
	path := filepath.Join(s.snapshotDir(id), fmt.Sprintf("%010d.json", version))
	if err := readJSON(path, &snapshot); err != nil {
		return nil, err
	}
	return &snapshot, nil
}

func (s *Store) ListSnapshotVersions(id string) ([]int64, error) {
	entries, err := os.ReadDir(s.snapshotDir(id))
	if errors.Is(err, os.ErrNotExist) {
		return []int64{}, nil
	}
	if err != nil {
		return nil, err
	}
	versions := make([]int64, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		var version int64
		if _, err := fmt.Sscanf(strings.TrimSuffix(entry.Name(), ".json"), "%d", &version); err != nil {
			continue
		}
		versions = append(versions, version)
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i] < versions[j] })
	return versions, nil
}

func (s *Store) CreateApproval(record *ApprovalRecord) error {
	err := writeJSONAtomic(s.approvalPath(record.ApprovalID), record, true)
	if errors.Is(err, os.ErrExist) {
		return ErrApprovalExists
	}
	return err
}

func (s *Store) LoadApproval(id string) (*ApprovalRecord, error) {
	var record ApprovalRecord
	err := readJSON(s.approvalPath(id), &record)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func (s *Store) SaveApproval(record *ApprovalRecord) error {
	return writeJSONAtomic(s.approvalPath(record.ApprovalID), record, false)
}
