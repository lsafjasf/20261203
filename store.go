package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store 以 JSON 文件持久化全部状态。
type Store struct {
	dir string
	mu  sync.Mutex

	Schemas   []SchemaVersion `json:"schemas"`
	Routes    []Route         `json:"routes"`
	Callers   []Caller        `json:"callers"`
	Examples  []Example       `json:"examples"`
	Overrides []Override      `json:"overrides"`
	Docs      []Doc           `json:"docs"`
	Snapshots []Snapshot      `json:"snapshots"`
}

func NewStore(dir string) (*Store, error) {
	s := &Store{dir: dir}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	load := func(name string, v any) error {
		data, err := os.ReadFile(filepath.Join(s.dir, name))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		return json.Unmarshal(data, v)
	}
	if err := load("schemas.json", &s.Schemas); err != nil {
		return err
	}
	if err := load("routes.json", &s.Routes); err != nil {
		return err
	}
	if err := load("callers.json", &s.Callers); err != nil {
		return err
	}
	if err := load("examples.json", &s.Examples); err != nil {
		return err
	}
	if err := load("overrides.json", &s.Overrides); err != nil {
		return err
	}
	if err := load("docs.json", &s.Docs); err != nil {
		return err
	}
	return load("snapshots.json", &s.Snapshots)
}

// save 将各集合写回独立 JSON 文件。
func (s *Store) save() error {
	write := func(name string, v any) error {
		data, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		tmp := filepath.Join(s.dir, name+".tmp")
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			return err
		}
		return os.Rename(tmp, filepath.Join(s.dir, name))
	}
	for name, v := range map[string]any{
		"schemas.json":   s.Schemas,
		"routes.json":    s.Routes,
		"callers.json":   s.Callers,
		"examples.json":  s.Examples,
		"overrides.json": s.Overrides,
		"docs.json":      s.Docs,
		"snapshots.json": s.Snapshots,
	} {
		if err := write(name, v); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	return nil
}

// locked 在持锁状态下执行变更并落盘。
func (s *Store) locked(fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(); err != nil {
		return err
	}
	return s.save()
}

func (s *Store) schemaByVersion(version int) *SchemaVersion {
	for i := range s.Schemas {
		if s.Schemas[i].Version == version {
			return &s.Schemas[i]
		}
	}
	return nil
}

func (s *Store) routeByID(id string) *Route {
	for i := range s.Routes {
		if s.Routes[i].ID == id {
			return &s.Routes[i]
		}
	}
	return nil
}

func (s *Store) docByRoute(routeID string) *Doc {
	for i := range s.Docs {
		if s.Docs[i].RouteID == routeID {
			return &s.Docs[i]
		}
	}
	return nil
}
