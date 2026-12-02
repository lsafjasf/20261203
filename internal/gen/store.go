package gen

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store persists contracts and test cases as JSON files. All state —
// case source, contract snapshot and stale status — lives in these files.
type Store struct {
	mu            sync.Mutex
	dir           string
	contractsFile string
	casesFile     string
	Contracts     map[string]*Contract `json:"-"`
	Cases         map[string]*TestCase `json:"-"`
	caseOrder     []string
}

type contractsDisk struct {
	Contracts []*Contract `json:"contracts"`
}

type casesDisk struct {
	Cases []*TestCase `json:"cases"`
}

func OpenStore(dir string) (*Store, error) {
	s := &Store{
		dir:           dir,
		contractsFile: filepath.Join(dir, "contracts.json"),
		casesFile:     filepath.Join(dir, "cases.json"),
		Contracts:     map[string]*Contract{},
		Cases:         map[string]*TestCase{},
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

// Lock and Unlock expose the store mutex for read-only handlers.
func (s *Store) Lock()   { s.mu.Lock() }
func (s *Store) Unlock() { s.mu.Unlock() }

func (s *Store) load() error {
	if data, err := os.ReadFile(s.contractsFile); err == nil {
		var d contractsDisk
		if err := json.Unmarshal(data, &d); err != nil {
			return fmt.Errorf("parse contracts.json: %w", err)
		}
		for _, c := range d.Contracts {
			s.Contracts[c.ID] = c
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if data, err := os.ReadFile(s.casesFile); err == nil {
		var d casesDisk
		if err := json.Unmarshal(data, &d); err != nil {
			return fmt.Errorf("parse cases.json: %w", err)
		}
		for _, tc := range d.Cases {
			s.Cases[tc.ID] = tc
			s.caseOrder = append(s.caseOrder, tc.ID)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// SaveContracts writes contracts.json atomically.
func (s *Store) SaveContracts() error {
	list := make([]*Contract, 0, len(s.Contracts))
	for _, c := range s.Contracts {
		list = append(list, c)
	}
	return writeJSONAtomic(s.contractsFile, contractsDisk{Contracts: list})
}

// SaveCases writes cases.json atomically, preserving insertion order.
func (s *Store) SaveCases() error {
	list := make([]*TestCase, 0, len(s.Cases))
	seen := map[string]bool{}
	for _, id := range s.caseOrder {
		if tc, ok := s.Cases[id]; ok {
			list = append(list, tc)
			seen[id] = true
		}
	}
	for id, tc := range s.Cases {
		if !seen[id] {
			list = append(list, tc)
		}
	}
	return writeJSONAtomic(s.casesFile, casesDisk{Cases: list})
}

func (s *Store) AddCase(tc *TestCase) {
	if _, ok := s.Cases[tc.ID]; !ok {
		s.caseOrder = append(s.caseOrder, tc.ID)
	}
	s.Cases[tc.ID] = tc
}

func (s *Store) OrderedCases() []*TestCase {
	out := make([]*TestCase, 0, len(s.Cases))
	seen := map[string]bool{}
	for _, id := range s.caseOrder {
		if tc, ok := s.Cases[id]; ok {
			out = append(out, tc)
			seen[id] = true
		}
	}
	for id, tc := range s.Cases {
		if !seen[id] {
			out = append(out, tc)
		}
	}
	return out
}

func writeJSONAtomic(path string, v any) error {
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
