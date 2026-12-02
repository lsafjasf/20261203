package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

type filtersFile struct {
	UpdatedAt time.Time     `json:"updatedAt"`
	Filters   []SavedFilter `json:"filters"`
}

type snapshotsFile struct {
	UpdatedAt time.Time  `json:"updatedAt"`
	Snapshots []Snapshot `json:"snapshots"`
}

type tasksFile struct {
	UpdatedAt time.Time       `json:"updatedAt"`
	Tasks     []ExecutionTask `json:"tasks"`
}

type Store struct {
	mu        sync.RWMutex
	dir       string
	records   []Record
	state     RuntimeState
	filters   []SavedFilter
	snapshots []Snapshot
	tasks     []ExecutionTask
}

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	store := &Store{dir: dir}

	if err := loadOrSeed(store, "records.json", &store.records, seedRecords); err != nil {
		return nil, err
	}
	if err := loadOrSeed(store, "state.json", &store.state, newRuntimeState); err != nil {
		return nil, err
	}

	var filters filtersFile
	if err := store.loadJSON("filters.json", &filters); err != nil {
		return nil, err
	}
	store.filters = filters.Filters
	if store.filters == nil {
		store.filters = []SavedFilter{}
	}

	var snapshots snapshotsFile
	if err := store.loadJSON("snapshots.json", &snapshots); err != nil {
		return nil, err
	}
	store.snapshots = snapshots.Snapshots
	if store.snapshots == nil {
		store.snapshots = []Snapshot{}
	}

	var tasks tasksFile
	if err := store.loadJSON("tasks.json", &tasks); err != nil {
		return nil, err
	}
	store.tasks = tasks.Tasks
	if store.tasks == nil {
		store.tasks = []ExecutionTask{}
	}

	store.normalize()
	if err := store.persistAllLocked(); err != nil {
		return nil, err
	}
	return store, nil
}

func loadOrSeed[T any](s *Store, name string, target *T, seed func() T) error {
	path := filepath.Join(s.dir, name)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		*target = seed()
		return s.writeJSONLocked(name, *target)
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("decode %s: %w", name, err)
	}
	return nil
}

func (s *Store) loadJSON(name string, target any) error {
	path := filepath.Join(s.dir, name)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("decode %s: %w", name, err)
	}
	return nil
}

func (s *Store) normalize() {
	if s.state.FieldVersions == nil {
		s.state.FieldVersions = map[string]int{}
	}
	for _, field := range fieldCatalog {
		if s.state.FieldVersions[field.Key] == 0 {
			s.state.FieldVersions[field.Key] = 1
		}
	}
	if s.state.SourceRevision == 0 {
		s.state.SourceRevision = 1
	}
	if s.state.RevokedPermissions == nil {
		s.state.RevokedPermissions = []string{}
	}
	if s.state.PermissionVersion == 0 {
		s.state.PermissionVersion = 1
	}
}

func (s *Store) persistAllLocked() error {
	if err := s.writeJSONLocked("records.json", s.records); err != nil {
		return err
	}
	if err := s.writeJSONLocked("state.json", s.state); err != nil {
		return err
	}
	if err := s.writeJSONLocked("filters.json", filtersFile{
		UpdatedAt: time.Now().UTC(), Filters: s.filters,
	}); err != nil {
		return err
	}
	if err := s.writeJSONLocked("snapshots.json", snapshotsFile{
		UpdatedAt: time.Now().UTC(), Snapshots: s.snapshots,
	}); err != nil {
		return err
	}
	return s.writeJSONLocked("tasks.json", tasksFile{
		UpdatedAt: time.Now().UTC(), Tasks: s.tasks,
	})
}

func (s *Store) writeJSONLocked(name string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", name, err)
	}
	raw = append(raw, '\n')
	tmp := filepath.Join(s.dir, "."+name+".tmp")
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := os.Rename(tmp, filepath.Join(s.dir, name)); err != nil {
		return fmt.Errorf("replace %s: %w", name, err)
	}
	return nil
}

func (s *Store) Data() ([]Record, RuntimeState) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.records), cloneState(s.state)
}

func (s *Store) UpdateRuntime(records []Record, state RuntimeState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records = slices.Clone(records)
	s.state = cloneState(state)
	if err := s.writeJSONLocked("records.json", s.records); err != nil {
		return err
	}
	return s.writeJSONLocked("state.json", s.state)
}

func (s *Store) ListFilters() []SavedFilter {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]SavedFilter, len(s.filters))
	for i, filter := range s.filters {
		result[i] = cloneFilter(filter)
	}
	slices.SortFunc(result, func(a, b SavedFilter) int {
		return b.UpdatedAt.Compare(a.UpdatedAt)
	})
	return result
}

func (s *Store) GetFilter(id string) (SavedFilter, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	idx := slices.IndexFunc(s.filters, func(f SavedFilter) bool { return f.ID == id })
	if idx < 0 {
		return SavedFilter{}, false
	}
	return cloneFilter(s.filters[idx]), true
}

func (s *Store) UpsertFilter(filter SavedFilter) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := slices.IndexFunc(s.filters, func(f SavedFilter) bool { return f.ID == filter.ID })
	cloned := cloneFilter(filter)
	if idx < 0 {
		s.filters = append(s.filters, cloned)
	} else {
		s.filters[idx] = cloned
	}
	return s.writeJSONLocked("filters.json", filtersFile{
		UpdatedAt: time.Now().UTC(), Filters: s.filters,
	})
}

func (s *Store) GetSnapshot(id string) (Snapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	idx := slices.IndexFunc(s.snapshots, func(snapshot Snapshot) bool { return snapshot.ID == id })
	if idx < 0 {
		return Snapshot{}, false
	}
	return cloneSnapshot(s.snapshots[idx]), true
}

func (s *Store) UpsertSnapshot(snapshot Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := slices.IndexFunc(s.snapshots, func(item Snapshot) bool { return item.ID == snapshot.ID })
	cloned := cloneSnapshot(snapshot)
	if idx < 0 {
		s.snapshots = append(s.snapshots, cloned)
	} else {
		s.snapshots[idx] = cloned
	}
	return s.writeJSONLocked("snapshots.json", snapshotsFile{
		UpdatedAt: time.Now().UTC(), Snapshots: s.snapshots,
	})
}

func (s *Store) GetTask(id string) (ExecutionTask, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	idx := slices.IndexFunc(s.tasks, func(task ExecutionTask) bool { return task.ID == id })
	if idx < 0 {
		return ExecutionTask{}, false
	}
	return s.tasks[idx], true
}

func (s *Store) UpsertTask(task ExecutionTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := slices.IndexFunc(s.tasks, func(item ExecutionTask) bool { return item.ID == task.ID })
	if idx < 0 {
		s.tasks = append(s.tasks, task)
	} else {
		s.tasks[idx] = task
	}
	return s.writeJSONLocked("tasks.json", tasksFile{
		UpdatedAt: time.Now().UTC(), Tasks: s.tasks,
	})
}

func cloneState(state RuntimeState) RuntimeState {
	state.FieldVersions = cloneMap(state.FieldVersions)
	state.RevokedPermissions = slices.Clone(state.RevokedPermissions)
	return state
}

func cloneMap(input map[string]int) map[string]int {
	result := make(map[string]int, len(input))
	for key, value := range input {
		result[key] = value
	}
	return result
}

func cloneFilter(filter SavedFilter) SavedFilter {
	filter.Tree = cloneTree(filter.Tree)
	filter.Estimate.ConditionStats = slices.Clone(filter.Estimate.ConditionStats)
	return filter
}

func cloneSnapshot(snapshot Snapshot) Snapshot {
	snapshot.Tree = cloneTree(snapshot.Tree)
	snapshot.FieldVersions = cloneMap(snapshot.FieldVersions)
	snapshot.ResultIDs = slices.Clone(snapshot.ResultIDs)
	snapshot.RecalculatedNodeIDs = slices.Clone(snapshot.RecalculatedNodeIDs)
	snapshot.Invalidations = slices.Clone(snapshot.Invalidations)
	for i := range snapshot.LeafResults {
		snapshot.LeafResults[i].MatchedIDs = slices.Clone(snapshot.LeafResults[i].MatchedIDs)
	}
	return snapshot
}
