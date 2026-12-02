package refactor

import (
	"fmt"
	"sort"
	"sync"
)

type CodeUnit struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Symbol   string `json:"symbol"`
	Revision int    `json:"revision"`
	Hash     string `json:"hash"`
}

type IncrementalUpdater struct {
	mu    sync.Mutex
	units map[string]CodeUnit
}

func NewIncrementalUpdater(graph SourceGraph) *IncrementalUpdater {
	updater := &IncrementalUpdater{units: make(map[string]CodeUnit, len(graph.Locations))}
	for _, location := range graph.Locations {
		updater.units[location.ID] = CodeUnit{
			ID: location.ID, Path: location.Path, Symbol: location.Symbol,
			Revision: 1, Hash: hashValue(location.Path + location.Symbol),
		}
	}
	return updater
}

func (u *IncrementalUpdater) Recompute(locationIDs []string) ([]string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	ids := uniqueStrings(locationIDs)
	for _, id := range ids {
		if _, ok := u.units[id]; !ok {
			return nil, fmt.Errorf("unknown code location %q", id)
		}
	}
	for _, id := range ids {
		unit := u.units[id]
		unit.Revision++
		unit.Hash = hashValue(fmt.Sprintf("%s:%s:%d", unit.ID, unit.Hash, unit.Revision))
		u.units[id] = unit
	}
	return ids, nil
}

func (u *IncrementalUpdater) Snapshot() map[string]int {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := make(map[string]int, len(u.units))
	for id, unit := range u.units {
		out[id] = unit.Revision
	}
	return out
}

func (u *IncrementalUpdater) SnapshotState() map[string]CodeUnit {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := make(map[string]CodeUnit, len(u.units))
	for id, unit := range u.units {
		out[id] = unit
	}
	return out
}

func (u *IncrementalUpdater) Restore(revisions map[string]int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for id, revision := range revisions {
		unit, ok := u.units[id]
		if !ok {
			continue
		}
		unit.Revision = revision
		unit.Hash = hashValue(fmt.Sprintf("%s:%s:%d", unit.ID, unit.Path, revision))
		u.units[id] = unit
	}
}

func (u *IncrementalUpdater) RestoreState(state map[string]CodeUnit) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for id, saved := range state {
		unit, ok := u.units[id]
		if !ok {
			continue
		}
		unit.Revision = saved.Revision
		unit.Hash = saved.Hash
		u.units[id] = unit
	}
}

func (u *IncrementalUpdater) Units() []CodeUnit {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := make([]CodeUnit, 0, len(u.units))
	for _, unit := range u.units {
		out = append(out, unit)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
