package store

import (
	"fmt"

	"specdiff/internal/model"
)

func (s *Store) Catalog() *model.Catalog {
	return s.catalog
}

func (s *Store) Runtime() model.Runtime {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.runtime
}

func (s *Store) SetRuntime(runtime model.Runtime) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runtime = runtime
	return s.writeJSON(runtimeFile, s.runtime)
}

func (s *Store) Baselines() []model.Baseline {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]model.Baseline, len(s.baselines))
	copy(result, s.baselines)
	return result
}

func (s *Store) Baseline(id string) (model.Baseline, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, baseline := range s.baselines {
		if baseline.ID == id {
			return baseline, true
		}
	}
	return model.Baseline{}, false
}

func (s *Store) UpdateBaseline(id string, mutate func(*model.Baseline) error) (model.Baseline, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.baselines {
		if s.baselines[index].ID != id {
			continue
		}
		updated := s.baselines[index]
		if err := mutate(&updated); err != nil {
			return model.Baseline{}, err
		}
		s.baselines[index] = updated
		if err := s.writeJSON(baselinesFile, s.baselines); err != nil {
			return model.Baseline{}, err
		}
		return updated, nil
	}
	return model.Baseline{}, fmt.Errorf("baseline %s: %w", id, ErrNotFound)
}

func (s *Store) Conflicts() []model.Conflict {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]model.Conflict, len(s.conflicts))
	copy(result, s.conflicts)
	return result
}

func (s *Store) AddConflict(conflict model.Conflict) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conflicts = append(s.conflicts, conflict)
	return s.writeJSON(conflictsFile, s.conflicts)
}

func (s *Store) ResolveConflict(id, resolvedAt string) (model.Conflict, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.conflicts {
		if s.conflicts[index].ID != id {
			continue
		}
		s.conflicts[index].State = "resolved"
		s.conflicts[index].ResolvedAt = resolvedAt
		s.conflicts[index].UpdatedAt = resolvedAt
		if err := s.writeJSON(conflictsFile, s.conflicts); err != nil {
			return model.Conflict{}, err
		}
		return s.conflicts[index], nil
	}
	return model.Conflict{}, fmt.Errorf("conflict %s: %w", id, ErrNotFound)
}

func (s *Store) LatestConflict(context model.ComparisonContext, fieldKey string) *model.Conflict {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for index := len(s.conflicts) - 1; index >= 0; index-- {
		conflict := s.conflicts[index]
		if conflict.Context == context && conflict.FieldKey == fieldKey && conflict.State == "open" {
			copy := conflict
			return &copy
		}
	}
	return nil
}

func (s *Store) Conclusions() []model.Conclusion {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]model.Conclusion, len(s.conclusions))
	copy(result, s.conclusions)
	return result
}

func (s *Store) AddConclusion(conclusion model.Conclusion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conclusions = append(s.conclusions, conclusion)
	return s.writeJSON(conclusionsFile, s.conclusions)
}

func (s *Store) ReplaceConclusions(conclusions []model.Conclusion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := make([]model.Conclusion, len(conclusions))
	copy(copied, conclusions)
	s.conclusions = copied
	return s.writeJSON(conclusionsFile, s.conclusions)
}

func (s *Store) LatestConclusion(context model.ComparisonContext, fieldKey string) *model.Conclusion {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for index := len(s.conclusions) - 1; index >= 0; index-- {
		conclusion := s.conclusions[index]
		if conclusion.Context != context || conclusion.FieldKey != fieldKey {
			continue
		}
		if conclusion.State == "superseded" {
			continue
		}
		copy := conclusion
		return &copy
	}
	return nil
}

func (s *Store) Snapshots() []model.DiffSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]model.DiffSnapshot, len(s.diffs))
	copy(result, s.diffs)
	return result
}

func (s *Store) AddSnapshot(snapshot model.DiffSnapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.diffs = append(s.diffs, snapshot)
	return s.writeJSON(diffsFile, s.diffs)
}

func (s *Store) FindSnapshot(id string) (model.DiffSnapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, snapshot := range s.diffs {
		if snapshot.ID == id {
			return snapshot, true
		}
	}
	return model.DiffSnapshot{}, false
}

func (s *Store) LatestSnapshot(context model.ComparisonContext, baselineRevision int) (model.DiffSnapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for index := len(s.diffs) - 1; index >= 0; index-- {
		snapshot := s.diffs[index]
		if snapshot.Context != context {
			continue
		}
		if snapshot.BaselineRevision != baselineRevision {
			continue
		}
		return snapshot, true
	}
	return model.DiffSnapshot{}, false
}
