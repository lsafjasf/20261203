package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Store 以 JSON 文件为持久化载体，内存缓存 + 写时落盘。
type Store struct {
	mu          sync.Mutex
	dir         string
	Experiments []Experiment     `json:"experiments"`
	Conclusions []Conclusion     `json:"conclusions"`
	Backfills   []BackfillRecord `json:"backfills"`
}

func NewStore(dir string) (*Store, error) {
	s := &Store{dir: dir}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := s.load("experiments.json", &s.Experiments); err != nil {
		return nil, err
	}
	if err := s.load("conclusions.json", &s.Conclusions); err != nil {
		return nil, err
	}
	if err := s.load("backfill_records.json", &s.Backfills); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load(name string, v any) error {
	path := filepath.Join(s.dir, name)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s.write(name, v) // 初始化空文件
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, v)
}

// write 调用方须已持有锁。
func (s *Store) write(name string, v any) error {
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

func (s *Store) saveExperiments() error { return s.write("experiments.json", s.Experiments) }
func (s *Store) saveConclusions() error { return s.write("conclusions.json", s.Conclusions) }
func (s *Store) saveBackfills() error   { return s.write("backfill_records.json", s.Backfills) }

func (s *Store) findExperiment(id string) *Experiment {
	for i := range s.Experiments {
		if s.Experiments[i].ID == id {
			return &s.Experiments[i]
		}
	}
	return nil
}

func (s *Store) findConclusion(id string) *Conclusion {
	for i := range s.Conclusions {
		if s.Conclusions[i].ID == id {
			return &s.Conclusions[i]
		}
	}
	return nil
}
