package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Store 把规则、说明、例外、历史版本分别持久化到 data/ 下的 JSON 文件。
type Store struct {
	dir string
	mu  sync.Mutex

	Rules        map[string]*Rule        `json:"rules"`
	Explanations map[string]*Explanation `json:"explanations"`
	Exceptions   map[string]*Exception   `json:"exceptions"`
	History      []HistoryEntry          `json:"history"`
}

func NewStore(dir string) *Store {
	return &Store{
		dir:          dir,
		Rules:        map[string]*Rule{},
		Explanations: map[string]*Explanation{},
		Exceptions:   map[string]*Exception{},
		History:      []HistoryEntry{},
	}
}

// Load 从 JSON 文件恢复状态；文件不存在时视为空集合。
func (s *Store) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadFile("rules.json", &s.Rules); err != nil {
		return err
	}
	if err := s.loadFile("explanations.json", &s.Explanations); err != nil {
		return err
	}
	if err := s.loadFile("exceptions.json", &s.Exceptions); err != nil {
		return err
	}
	return s.loadFile("history.json", &s.History)
}

func (s *Store) loadFile(name string, v any) error {
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, v)
}

// Save 把全部集合原子写回各自 JSON 文件。调用前需已持有业务层锁。
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	if err := s.saveFile("rules.json", s.Rules); err != nil {
		return err
	}
	if err := s.saveFile("explanations.json", s.Explanations); err != nil {
		return err
	}
	if err := s.saveFile("exceptions.json", s.Exceptions); err != nil {
		return err
	}
	return s.saveFile("history.json", s.History)
}

func (s *Store) saveFile(name string, v any) error {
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
