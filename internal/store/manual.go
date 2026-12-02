package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"mockcontract/internal/generator"
)

// MarkManual flags a fixture as hand-edited. The flag survives regeneration
// and causes later invalidation to retain the edited body instead of
// silently overwriting it.
func (s *Store) MarkManual(id string) error {
	st, err := s.LoadState()
	if err != nil {
		return err
	}
	var entry *Entry
	for i := range st.Entries {
		if st.Entries[i].ID == id {
			entry = &st.Entries[i]
			break
		}
	}
	if entry == nil {
		return fmt.Errorf("fixture %q not found", id)
	}

	path := filepath.Join(s.Root, entry.FixtureFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var fixture generator.Fixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		return err
	}
	fixture.Manual = true
	if err := writeJSON(path, fixture); err != nil {
		return err
	}
	entry.Manual = true
	if _, err := s.appendSnapshot("manual-edit", *entry, fixture); err != nil {
		return err
	}
	return writeJSON(s.statePath(), st)
}

// ReadFixture loads a persisted fixture by its id.
func (s *Store) ReadFixture(id string) (generator.Fixture, Entry, error) {
	st, err := s.LoadState()
	if err != nil {
		return generator.Fixture{}, Entry{}, err
	}
	for _, e := range st.Entries {
		if e.ID != id {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(s.Root, e.FixtureFile))
		if err != nil {
			return generator.Fixture{}, Entry{}, err
		}
		var fixture generator.Fixture
		if err := json.Unmarshal(raw, &fixture); err != nil {
			return generator.Fixture{}, Entry{}, err
		}
		return fixture, e, nil
	}
	return generator.Fixture{}, Entry{}, fmt.Errorf("fixture %q not found", id)
}

// SnapshotFiles lists version snapshot files for one fixture, oldest first.
func (s *Store) SnapshotFiles(id string) ([]string, error) {
	dir := filepath.Join(s.Root, "snapshots", hashName(id))
	names, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	files := make([]string, 0, len(names))
	for _, n := range names {
		if !n.IsDir() {
			files = append(files, relPath(s.Root, filepath.Join(dir, n.Name())))
		}
	}
	sort.Strings(files)
	return files, nil
}

// ReadSnapshot loads one snapshot by its store-relative path.
func (s *Store) ReadSnapshot(rel string) (Snapshot, error) {
	raw, err := os.ReadFile(filepath.Join(s.Root, rel))
	if err != nil {
		return Snapshot{}, err
	}
	var snap Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}
