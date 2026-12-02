package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"rulecraft/internal/rules"
)

type Store struct {
	mu       sync.RWMutex
	dir      string
	rules    []rules.Rule
	versions []rules.VersionRecord
	hits     []rules.HitRecord
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	store := &Store{dir: dir}
	var err error
	store.rules, err = readJSON[[]rules.Rule](filepath.Join(dir, "rules.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	store.versions, err = readJSON[[]rules.VersionRecord](filepath.Join(dir, "versions.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	store.hits, err = readJSON[[]rules.HitRecord](filepath.Join(dir, "hits.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if store.rules == nil {
		store.seed()
	}
	if store.versions == nil {
		store.versions = []rules.VersionRecord{}
	}
	if store.hits == nil {
		store.hits = []rules.HitRecord{}
	}
	if err := store.persistAll(); err != nil {
		return nil, err
	}
	return store, nil
}

func (store *Store) Rules() []rules.Rule {
	store.mu.RLock()
	defer store.mu.RUnlock()
	return cloneRules(store.rules)
}

func (store *Store) Rule(id string) (rules.Rule, bool) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	for _, rule := range store.rules {
		if rule.ID == id {
			return cloneRule(rule), true
		}
	}
	return rules.Rule{}, false
}

func (store *Store) SaveRule(candidate rules.Rule, enable bool) (rules.Rule, error) {
	store.mu.Lock()
	defer store.mu.Unlock()

	now := rules.Now()
	candidate.UpdatedAt = now
	index := -1
	for i := range store.rules {
		if store.rules[i].ID == candidate.ID {
			index = i
			break
		}
	}

	previousVersion := 0
	if index >= 0 {
		previousVersion = store.rules[index].Version
		if store.rules[index].CreatedAt != "" {
			candidate.CreatedAt = store.rules[index].CreatedAt
		}
	} else if candidate.CreatedAt == "" {
		candidate.CreatedAt = now
	}

	if enable {
		candidate.Version = previousVersion + 1
		candidate.Status = rules.StatusEnabled
	} else {
		candidate.Version = previousVersion
		if candidate.Status != rules.StatusDraft && candidate.Status != rules.StatusStaged {
			candidate.Status = rules.StatusStaged
		}
	}

	if index >= 0 {
		store.rules[index] = candidate
	} else {
		store.rules = append(store.rules, candidate)
	}
	if enable {
		store.versions = append(store.versions, rules.VersionRecord{
			ID:        rules.NewID("ver"),
			RuleID:    candidate.ID,
			Version:   candidate.Version,
			EnabledAt: now,
			Rule:      cloneRule(candidate),
		})
	}
	if err := store.persistRulesAndVersions(); err != nil {
		return rules.Rule{}, err
	}
	return cloneRule(candidate), nil
}

func (store *Store) Versions(ruleID string) []rules.VersionRecord {
	store.mu.RLock()
	defer store.mu.RUnlock()
	result := make([]rules.VersionRecord, 0)
	for _, version := range store.versions {
		if ruleID == "" || version.RuleID == ruleID {
			result = append(result, cloneVersion(version))
		}
	}
	return result
}

func (store *Store) AddHits(records []rules.HitRecord) error {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.hits = append(store.hits, records...)
	return store.writeJSON("hits.json", store.hits)
}

func (store *Store) Hits(limit int) []rules.HitRecord {
	store.mu.RLock()
	defer store.mu.RUnlock()
	if limit <= 0 || limit > len(store.hits) {
		limit = len(store.hits)
	}
	start := len(store.hits) - limit
	result := make([]rules.HitRecord, limit)
	copy(result, store.hits[start:])
	return result
}

func (store *Store) persistAll() error {
	if err := store.writeJSON("rules.json", store.rules); err != nil {
		return err
	}
	if err := store.writeJSON("versions.json", store.versions); err != nil {
		return err
	}
	return store.writeJSON("hits.json", store.hits)
}

func (store *Store) persistRulesAndVersions() error {
	if err := store.writeJSON("rules.json", store.rules); err != nil {
		return err
	}
	return store.writeJSON("versions.json", store.versions)
}

func (store *Store) writeJSON(name string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", name, err)
	}
	data = append(data, '\n')
	temp, err := os.CreateTemp(store.dir, "."+name+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp %s: %w", name, err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return fmt.Errorf("write temp %s: %w", name, err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("sync temp %s: %w", name, err)
	}
	if err := temp.Chmod(0o644); err != nil {
		temp.Close()
		return fmt.Errorf("chmod temp %s: %w", name, err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temp %s: %w", name, err)
	}
	if err := os.Rename(tempName, filepath.Join(store.dir, name)); err != nil {
		return fmt.Errorf("replace %s: %w", name, err)
	}
	return nil
}

func readJSON[T any](path string) (T, error) {
	var zero T
	data, err := os.ReadFile(path)
	if err != nil {
		return zero, err
	}
	if err := json.Unmarshal(data, &zero); err != nil {
		return zero, fmt.Errorf("parse %s: %w", path, err)
	}
	return zero, nil
}
