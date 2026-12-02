package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// Store 以 JSON 文件持久化调用链、未知结果与补偿记录。
type Store struct {
	mu            sync.Mutex
	dir           string
	Chains        map[string]*Chain `json:"chains"`
	Unknowns      []UnknownRecord   `json:"unknowns"`
	Compensations []Compensation    `json:"compensations"`
}

type storeSnapshot struct {
	Chains        map[string]*Chain `json:"chains"`
	Unknowns      []UnknownRecord   `json:"unknowns"`
	Compensations []Compensation    `json:"compensations"`
}

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, Chains: map[string]*Chain{}}
	data, err := os.ReadFile(filepath.Join(dir, "calls.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var snap storeSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, fmt.Errorf("parse calls.json: %w", err)
	}
	if snap.Chains != nil {
		s.Chains = snap.Chains
	}
	s.Unknowns = snap.Unknowns
	s.Compensations = snap.Compensations
	return s, nil
}

// save 原子写：先写临时文件再 rename。
func (s *Store) saveLocked() error {
	snap := storeSnapshot{Chains: s.Chains, Unknowns: s.Unknowns, Compensations: s.Compensations}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, "calls.json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, "calls.json"))
}

func (s *Store) PutChain(c *Chain) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Chains[c.ID] = c
	return s.saveLocked()
}

func (s *Store) GetChain(id string) (*Chain, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.Chains[id]
	return c, ok
}

func (s *Store) FindByIdempotencyKey(key string) (*Chain, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.Chains {
		if c.IdempotencyKey == key {
			return c, true
		}
	}
	return nil, false
}

func (s *Store) ListChains(status string) []*Chain {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Chain, 0, len(s.Chains))
	for _, c := range s.Chains {
		if status == "" || string(c.Status) == status {
			out = append(out, c)
		}
	}
	return out
}

func (s *Store) AddUnknown(u UnknownRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Unknowns = append(s.Unknowns, u)
	return s.saveLocked()
}

func (s *Store) MarkReconciled(chainID, note string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Unknowns {
		if s.Unknowns[i].ChainID == chainID && !s.Unknowns[i].Reconciled {
			s.Unknowns[i].Reconciled = true
			s.Unknowns[i].ReconcileNote = note
		}
	}
	return s.saveLocked()
}

func (s *Store) AddCompensation(c Compensation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Compensations = append(s.Compensations, c)
	return s.saveLocked()
}
