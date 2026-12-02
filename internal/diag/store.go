package diag

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var validID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,96}$`)

type Store struct {
	dir string
	mu  sync.Mutex
}

func NewStore(dir string) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		dir = "data"
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve data directory: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(absolute, "cases"), 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	return &Store{dir: absolute}, nil
}

func (s *Store) Dir() string {
	return s.dir
}

func (s *Store) Get(id string) (*Case, error) {
	if !validID.MatchString(id) {
		return nil, ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read(id)
}

func (s *Store) List() ([]*Case, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(filepath.Join(s.dir, "cases"))
	if err != nil {
		return nil, err
	}
	cases := make([]*Case, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		if !validID.MatchString(id) {
			continue
		}
		item, readErr := s.read(id)
		if readErr != nil {
			return nil, readErr
		}
		cases = append(cases, item)
	}
	sort.Slice(cases, func(i, j int) bool {
		if cases[i].UpdatedAt.Equal(cases[j].UpdatedAt) {
			return cases[i].ID < cases[j].ID
		}
		return cases[i].UpdatedAt.After(cases[j].UpdatedAt)
	})
	return cases, nil
}

func (s *Store) Save(item *Case) error {
	if item == nil || !validID.MatchString(item.ID) {
		return fmt.Errorf("invalid case id")
	}
	item.SchemaVersion = SchemaVersion
	payload, err := json.MarshalIndent(item, "", "  ")
	if err != nil {
		return fmt.Errorf("encode case: %w", err)
	}
	payload = append(payload, '\n')

	s.mu.Lock()
	defer s.mu.Unlock()
	target := s.path(item.ID)
	temp, err := os.CreateTemp(filepath.Dir(target), ".case-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp case file: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o644); err != nil {
		temp.Close()
		return fmt.Errorf("set case file mode: %w", err)
	}
	if _, err := temp.Write(payload); err != nil {
		temp.Close()
		return fmt.Errorf("write case file: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("sync case file: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close case file: %w", err)
	}
	if err := os.Rename(tempName, target); err != nil {
		return fmt.Errorf("replace case file: %w", err)
	}
	return nil
}

func (s *Store) read(id string) (*Case, error) {
	payload, err := os.ReadFile(s.path(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read case %s: %w", id, err)
	}
	var item Case
	if err := json.Unmarshal(payload, &item); err != nil {
		return nil, fmt.Errorf("decode case %s: %w", id, err)
	}
	if item.ID != id {
		return nil, fmt.Errorf("case file %s contains id %s", id, item.ID)
	}
	return &item, nil
}

func (s *Store) path(id string) string {
	return filepath.Join(s.dir, "cases", id+".json")
}
