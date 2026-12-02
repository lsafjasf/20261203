package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"specdiff/internal/model"
)

const (
	baselinesFile   = "baselines.json"
	conflictsFile   = "conflicts.json"
	conclusionsFile = "conclusions.json"
	diffsFile       = "diffs.json"
	runtimeFile     = "runtime.json"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	mu          sync.RWMutex
	dir         string
	catalog     *model.Catalog
	baselines   []model.Baseline
	conflicts   []model.Conflict
	conclusions []model.Conclusion
	diffs       []model.DiffSnapshot
	runtime     model.Runtime
	now         func() time.Time
}

func New(dir string, catalog *model.Catalog) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	s := &Store{
		dir:     dir,
		catalog: catalog,
		now:     func() time.Time { return time.Now().UTC() },
	}

	var err error
	if s.runtime, err = s.loadRuntime(); err != nil {
		return nil, err
	}
	if s.baselines, err = s.loadBaselines(); err != nil {
		return nil, err
	}
	if s.conflicts, err = loadSlice[model.Conflict](s.path(conflictsFile)); err != nil {
		return nil, err
	}
	if s.conclusions, err = loadSlice[model.Conclusion](s.path(conclusionsFile)); err != nil {
		return nil, err
	}
	if s.diffs, err = loadSlice[model.DiffSnapshot](s.path(diffsFile)); err != nil {
		return nil, err
	}
	if err := s.ensureFiles(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) path(name string) string {
	return filepath.Join(s.dir, name)
}

func (s *Store) loadRuntime() (model.Runtime, error) {
	var runtime model.Runtime
	found, err := readJSON(s.path(runtimeFile), &runtime)
	if err != nil {
		return runtime, err
	}
	if found && runtime.ActiveSpecVersionID != "" {
		return runtime, nil
	}
	active := s.defaultSpecID()
	runtime = model.Runtime{ActiveSpecVersionID: active, Events: []model.SpecEvent{}}
	return runtime, s.writeJSON(runtimeFile, runtime)
}

func (s *Store) defaultSpecID() string {
	for _, spec := range s.catalog.SpecVersions {
		if spec.Status == "current" {
			return spec.ID
		}
	}
	return s.catalog.SpecVersions[0].ID
}

func (s *Store) loadBaselines() ([]model.Baseline, error) {
	var baselines []model.Baseline
	found, err := readJSON(s.path(baselinesFile), &baselines)
	if err != nil {
		return nil, err
	}
	if found && baselines != nil {
		return baselines, nil
	}
	now := s.now().Format(time.RFC3339Nano)
	baselines = make([]model.Baseline, 0, len(s.catalog.Baselines))
	for _, seed := range s.catalog.Baselines {
		values := cloneValues(seed.FieldSets[seed.InitialSpecVersionID])
		baselines = append(baselines, model.Baseline{
			ID:            seed.ID,
			Name:          seed.Name,
			Kind:          seed.Kind,
			Manual:        seed.Manual,
			Locked:        seed.Manual,
			SpecVersionID: seed.InitialSpecVersionID,
			Values:        values,
			Revision:      1,
			UpdatedAt:     now,
		})
	}
	return baselines, s.writeJSON(baselinesFile, baselines)
}

func cloneValues(values model.FieldSet) model.FieldSet {
	cloned := make(model.FieldSet, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}

func (s *Store) ensureFiles() error {
	files := []struct {
		name  string
		value any
	}{
		{baselinesFile, s.baselines},
		{conflictsFile, s.conflicts},
		{conclusionsFile, s.conclusions},
		{diffsFile, s.diffs},
		{runtimeFile, s.runtime},
	}
	for _, file := range files {
		if _, err := os.Stat(s.path(file.name)); errors.Is(err, os.ErrNotExist) {
			if err := s.writeJSON(file.name, file.value); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) writeJSON(name string, value any) error {
	return writeJSONAtomic(s.path(name), value)
}

func writeJSONAtomic(path string, value any) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".json-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)

	encoder := json.NewEncoder(temp)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		temp.Close()
		return fmt.Errorf("encode json: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("sync json: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close json: %w", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		return fmt.Errorf("replace json: %w", err)
	}
	return nil
}

func readJSON(path string, target any) (bool, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return false, fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}
	return true, nil
}

func loadSlice[T any](path string) ([]T, error) {
	items := []T{}
	found, err := readJSON(path, &items)
	if err != nil {
		return nil, err
	}
	if !found || items == nil {
		items = []T{}
	}
	return items, nil
}
