package service

import (
	"sort"

	"example.com/codexplain/internal/domain"
)

func (s *Service) Dashboard() *Dashboard {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := cloneState(s.state)
	view := &Dashboard{
		Workspace: state.Workspace, StatePath: s.store.Path(),
		SchemaVersion: state.SchemaVersion, Generation: state.Generation,
		Snapshot: state.Snapshot, Events: state.Events,
		DependencyOverrides: copyStringMap(state.Overrides),
	}
	if state.Snapshot == nil {
		return view
	}
	view.Stats.Files = len(state.Snapshot.Files)
	view.Stats.Dependencies = len(state.Snapshot.Dependencies.Dependencies)
	view.Stats.Symbols = len(state.Snapshot.Graph.Symbols)
	callers := make(map[string][]string)
	callees := make(map[string][]string)
	for _, edge := range state.Snapshot.Graph.Edges {
		if edge.Kind != "calls" {
			continue
		}
		callers[edge.To] = append(callers[edge.To], edge.From)
		callees[edge.From] = append(callees[edge.From], edge.To)
	}
	for _, symbol := range state.Snapshot.Graph.Symbols {
		item := domain.SymbolView{
			Symbol: symbol, Callers: callers[symbol.ID], Callees: callees[symbol.ID],
			Explanation: state.Explanations[symbol.ID],
		}
		view.Symbols = append(view.Symbols, item)
		if item.Explanation == nil {
			view.Stats.Missing++
			continue
		}
		view.Stats.ManualNotes += len(item.Explanation.ManualNotes)
		switch item.Explanation.Status {
		case "fresh":
			view.Stats.Fresh++
			if item.Explanation.Cache.Status == "fresh" {
				view.Stats.Cached++
			}
		case "stale":
			view.Stats.Stale++
		case "invalidated":
			view.Stats.Invalidated++
		default:
			view.Stats.Missing++
		}
	}
	for id, explanation := range state.Explanations {
		if explanation.Status != "stale" && explanation.Status != "invalidated" {
			continue
		}
		view.Affected = append(view.Affected, domain.ImpactReason{
			SymbolID: id, Reasons: []string{explanation.Cache.Reason},
		})
	}
	sort.Slice(view.Symbols, func(i, j int) bool {
		left := view.Symbols[i].Symbol
		right := view.Symbols[j].Symbol
		if left.File != right.File {
			return left.File < right.File
		}
		return left.StartLine < right.StartLine
	})
	sort.Slice(view.Affected, func(i, j int) bool {
		return view.Affected[i].SymbolID < view.Affected[j].SymbolID
	})
	return view
}

func (s *Service) StateJSON() *domain.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneState(s.state)
}

func (s *Service) Symbol(symbolID string) (domain.SymbolView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Snapshot == nil {
		return domain.SymbolView{}, ErrSymbolNotFound
	}
	for _, symbol := range s.state.Snapshot.Graph.Symbols {
		if symbol.ID != symbolID {
			continue
		}
		view := domain.SymbolView{Symbol: symbol, Explanation: cloneExplanation(s.state.Explanations[symbolID])}
		for _, edge := range s.state.Snapshot.Graph.Edges {
			if edge.Kind != "calls" {
				continue
			}
			if edge.To == symbolID {
				view.Callers = append(view.Callers, edge.From)
			}
			if edge.From == symbolID {
				view.Callees = append(view.Callees, edge.To)
			}
		}
		return view, nil
	}
	return domain.SymbolView{}, ErrSymbolNotFound
}

func copyStringMap(source map[string]string) map[string]string {
	result := make(map[string]string, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}
