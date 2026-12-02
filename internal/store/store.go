package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"chartadvisor/internal/domain"
	"chartadvisor/internal/seed"
)

type State struct {
	Datasets        map[string]*domain.Dataset
	Goals           map[string]*domain.Goal
	Recommendations map[string]*domain.Recommendation
	Locks           map[string]*domain.Lock
	Events          []domain.Event
}

type Store struct {
	Root  string
	mu    sync.RWMutex
	state *State
}

type datasetsFile struct {
	Datasets []*domain.Dataset `json:"datasets"`
	Goals    []*domain.Goal    `json:"goals"`
}

type recommendationsFile struct {
	Recommendations []*domain.Recommendation `json:"recommendations"`
}

type locksFile struct {
	Locks []*domain.Lock `json:"locks"`
}

type eventsFile struct {
	Events []domain.Event `json:"events"`
}

func Open(root string) (*Store, error) {
	store := &Store{Root: root}
	state, err := load(root)
	if err != nil {
		return nil, err
	}
	store.state = state
	if _, err := os.Stat(filepath.Join(root, "datasets.json")); errors.Is(err, os.ErrNotExist) {
		if err := store.saveLocked(); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func (s *Store) Update(change func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := change(s.state); err != nil {
		return err
	}
	return s.saveLocked()
}

func (s *Store) Read(view func(*State)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	view(s.state)
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(s.Root, 0o755); err != nil {
		return err
	}
	datasets := datasetsFile{}
	for _, dataset := range s.state.Datasets {
		datasets.Datasets = append(datasets.Datasets, dataset)
	}
	for _, goal := range s.state.Goals {
		datasets.Goals = append(datasets.Goals, goal)
	}
	recommendations := recommendationsFile{}
	for _, recommendation := range s.state.Recommendations {
		recommendations.Recommendations = append(recommendations.Recommendations, recommendation)
	}
	locks := locksFile{}
	for _, lock := range s.state.Locks {
		locks.Locks = append(locks.Locks, lock)
	}
	if err := writeJSON(filepath.Join(s.Root, "datasets.json"), datasets); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.Root, "recommendations.json"), recommendations); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.Root, "locks.json"), locks); err != nil {
		return err
	}
	return writeJSON(filepath.Join(s.Root, "events.json"), eventsFile{Events: s.state.Events})
}

func load(root string) (*State, error) {
	state := &State{
		Datasets:        map[string]*domain.Dataset{},
		Goals:           map[string]*domain.Goal{},
		Recommendations: map[string]*domain.Recommendation{},
		Locks:           map[string]*domain.Lock{},
	}
	var datasets datasetsFile
	ok, err := readJSON(filepath.Join(root, "datasets.json"), &datasets)
	if err != nil {
		return nil, err
	}
	if !ok {
		initialDatasets, initialGoals := seed.Initial(time.Now().UTC())
		for i := range initialDatasets {
			dataset := initialDatasets[i]
			state.Datasets[dataset.ID] = &dataset
		}
		for i := range initialGoals {
			goal := initialGoals[i]
			state.Goals[goal.ID] = &goal
		}
		return state, nil
	}
	for _, dataset := range datasets.Datasets {
		state.Datasets[dataset.ID] = dataset
	}
	for _, goal := range datasets.Goals {
		state.Goals[goal.ID] = goal
	}
	var recommendations recommendationsFile
	if _, err := readJSON(filepath.Join(root, "recommendations.json"), &recommendations); err != nil {
		return nil, err
	}
	for _, recommendation := range recommendations.Recommendations {
		state.Recommendations[recommendation.ID] = recommendation
	}
	var locks locksFile
	if _, err := readJSON(filepath.Join(root, "locks.json"), &locks); err != nil {
		return nil, err
	}
	for _, lock := range locks.Locks {
		state.Locks[lock.ID] = lock
	}
	var events eventsFile
	if _, err := readJSON(filepath.Join(root, "events.json"), &events); err != nil {
		return nil, err
	}
	state.Events = events.Events
	return state, nil
}

func readJSON(path string, target any) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if len(data) == 0 {
		return false, nil
	}
	if err := json.Unmarshal(data, target); err != nil {
		return false, fmt.Errorf("decode %s: %w", path, err)
	}
	return true, nil
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	temp := path + ".tmp"
	if err := os.WriteFile(temp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(temp, path)
}
