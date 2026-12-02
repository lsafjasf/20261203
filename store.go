package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// EntryStatus describes the lifecycle of a source task entry.
type EntryStatus string

const (
	StatusUnreleased EntryStatus = "unreleased"
	StatusPublished  EntryStatus = "published"
	StatusWithdrawn  EntryStatus = "withdrawn"
	StatusRolledBack EntryStatus = "rolled_back"
)

// Entry kinds produced by the local mock generator.
const (
	KindAdded   = "added"
	KindChanged = "changed"
	KindFixed   = "fixed"
)

var kindOrder = []string{KindAdded, KindChanged, KindFixed}

// Entry is a source task that release notes link to.
type Entry struct {
	ID        string      `json:"id"`
	Title     string      `json:"title"`
	Kind      string      `json:"kind"`
	Status    EntryStatus `json:"status"`
	UpdatedAt time.Time   `json:"updated_at"`
}

// NoteItem is one line of the draft release notes.
type NoteItem struct {
	EntryID     string `json:"entry_id"`
	Kind        string `json:"kind"`
	Text        string `json:"text"`
	Generated   string `json:"generated"`
	Manual      bool   `json:"manual"`
	Hidden      bool   `json:"hidden"`
	Stale       bool   `json:"stale"`
	StaleReason string `json:"stale_reason,omitempty"`
}

// Draft is the working (unpublished) release note.
type Draft struct {
	Version   string               `json:"version"`
	Order     map[string][]string  `json:"order"`
	Items     map[string]*NoteItem `json:"items"`
	UpdatedAt time.Time            `json:"updated_at"`
}

// Version is an immutable published snapshot.
type Version struct {
	ID          string                `json:"id"`
	PublishedAt time.Time             `json:"published_at"`
	Sections    map[string][]NoteItem `json:"sections"`
}

// Store persists everything as JSON files under dir.
type Store struct {
	dir string
	mu  sync.Mutex
}

func NewStore(dir string) *Store { return &Store{dir: dir} }

func (s *Store) entriesPath() string { return filepath.Join(s.dir, "entries.json") }
func (s *Store) draftPath() string   { return filepath.Join(s.dir, "draft.json") }
func (s *Store) versionsDir() string { return filepath.Join(s.dir, "versions") }

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) LoadEntries() ([]*Entry, error) {
	var entries []*Entry
	err := readJSON(s.entriesPath(), &entries)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return entries, err
}

func (s *Store) SaveEntries(entries []*Entry) error {
	return writeJSON(s.entriesPath(), entries)
}

func (s *Store) LoadDraft() (*Draft, error) {
	d := &Draft{}
	err := readJSON(s.draftPath(), d)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return d, err
}

func (s *Store) SaveDraft(d *Draft) error {
	d.UpdatedAt = time.Now().UTC()
	return writeJSON(s.draftPath(), d)
}

// SaveVersion writes a published snapshot. It refuses to overwrite an
// existing file so published versions can never be silently rewritten.
func (s *Store) SaveVersion(v *Version) error {
	path := filepath.Join(s.versionsDir(), v.ID+".json")
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("version %s already exists and is immutable", v.ID)
	}
	return writeJSON(path, v)
}

func (s *Store) ListVersions() ([]*Version, error) {
	entries, err := os.ReadDir(s.versionsDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var versions []*Version
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		var v Version
		if err := readJSON(filepath.Join(s.versionsDir(), e.Name()), &v); err != nil {
			return nil, err
		}
		versions = append(versions, &v)
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i].ID < versions[j].ID })
	return versions, nil
}

func (s *Store) LoadVersion(id string) (*Version, error) {
	var v Version
	if err := readJSON(filepath.Join(s.versionsDir(), id+".json"), &v); err != nil {
		return nil, err
	}
	return &v, nil
}
