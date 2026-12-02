package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"example.com/codexplain/internal/domain"
)

var (
	ErrSymbolNotFound    = errors.New("symbol not found")
	ErrNoRollbackPoint   = errors.New("no earlier explanation version")
	ErrAlreadyRolledBack = errors.New("explanation is already rolled back; regenerate it first")
)

func (s *Service) Generate(symbolID string, force bool, reason string) (*domain.Explanation, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	explanation, hit, err := s.generateLocked(symbolID, force, reason)
	if err != nil {
		return nil, false, err
	}
	s.appendEvent("generate", "生成本地 mock 说明", map[string]string{
		"symbol": symbolID, "cache": cacheHitLabel(hit),
	})
	if err := s.store.Save(s.state); err != nil {
		return nil, false, err
	}
	return cloneExplanation(explanation), hit, nil
}

func (s *Service) generateLocked(symbolID string, force bool, reason string) (*domain.Explanation, bool, error) {
	symbol, snapshot, err := s.currentSymbol(symbolID)
	if err != nil {
		return nil, false, err
	}
	key := cacheKey(symbol, snapshot, s.generator.Version)
	existing := s.state.Explanations[symbolID]
	if !force && existing != nil && existing.Auto != nil &&
		existing.Status == "fresh" && existing.Cache.Status == "fresh" &&
		existing.Cache.Key == key {
		return existing, true, nil
	}

	if existing == nil {
		existing = &domain.Explanation{
			SymbolID: symbolID, Status: "missing", ManualNotes: []domain.ManualNote{},
		}
		s.state.Explanations[symbolID] = existing
	}
	if existing.Auto != nil {
		existing.History = append(existing.History, domain.ExplanationVersion{
			Number: existing.Version, Auto: *existing.Auto,
			Binding: existing.Binding, Lines: existing.Lines,
			Reason: firstReason(reason), CreatedAt: existing.UpdatedAt,
		})
	}
	auto := s.generator.Generate(symbol, *snapshot)
	existing.Auto = &auto
	existing.Binding = bindingFor(symbol, snapshot)
	existing.Lines = spanFor(symbol)
	existing.Version++
	existing.Status = "fresh"
	existing.Cache = domain.CacheState{
		Key: key, Status: "fresh", GeneratedAt: auto.GeneratedAt,
	}
	existing.UpdatedAt = now()
	return existing, false, nil
}

func (s *Service) RegenerateAffected() ([]domain.ImpactReason, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var result []domain.ImpactReason
	for id, explanation := range s.state.Explanations {
		if explanation.Status != "stale" && explanation.Status != "invalidated" {
			continue
		}
		if _, _, err := s.generateLocked(id, true, "重算受影响说明"); err != nil {
			result = append(result, domain.ImpactReason{SymbolID: id, Reasons: []string{err.Error()}})
			continue
		}
		result = append(result, domain.ImpactReason{
			SymbolID: id, Reasons: []string{"已按当前快照重新生成"},
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].SymbolID < result[j].SymbolID })
	s.appendEvent("regenerate", "重算受影响说明", map[string]string{"count": itoa(len(result))})
	if err := s.store.Save(s.state); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) Rollback(symbolID string) (*domain.Explanation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	explanation := s.state.Explanations[symbolID]
	if explanation == nil || len(explanation.History) == 0 {
		return nil, ErrNoRollbackPoint
	}
	if explanation.Status == "invalidated" {
		return nil, ErrAlreadyRolledBack
	}
	previous := explanation.History[len(explanation.History)-1]
	if explanation.Auto != nil {
		explanation.History = append(explanation.History, domain.ExplanationVersion{
			Number: explanation.Version, Auto: *explanation.Auto,
			Binding: explanation.Binding, Lines: explanation.Lines,
			Reason: "回滚前保留的版本", CreatedAt: explanation.UpdatedAt,
		})
	}
	explanation.Auto = &previous.Auto
	explanation.Binding = previous.Binding
	explanation.Lines = previous.Lines
	explanation.Version++
	explanation.Status = "invalidated"
	explanation.Cache = domain.CacheState{
		Key: explanation.Cache.Key, Status: "invalidated",
		InvalidatedAt: now(), Reason: fmt.Sprintf("已回滚到 v%d，旧缓存失效", previous.Number),
	}
	explanation.UpdatedAt = now()
	s.appendEvent("rollback", "回滚说明并失效缓存", map[string]string{
		"symbol": symbolID, "targetVersion": itoa(previous.Number),
	})
	if err := s.store.Save(s.state); err != nil {
		return nil, err
	}
	return cloneExplanation(explanation), nil
}

func (s *Service) AddManualNote(symbolID, text, author string) (*domain.Explanation, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errors.New("manual note text is required")
	}
	if author == "" {
		author = "local-user"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	explanation := s.state.Explanations[symbolID]
	if explanation == nil {
		if _, _, err := s.currentSymbol(symbolID); err != nil {
			return nil, ErrSymbolNotFound
		}
		explanation = &domain.Explanation{
			SymbolID: symbolID, Status: "missing", ManualNotes: []domain.ManualNote{},
		}
		s.state.Explanations[symbolID] = explanation
	}
	note := domain.ManualNote{
		ID:   "note_" + fingerprint(symbolID, text, itoa(len(explanation.ManualNotes)), fmt.Sprintf("%d", now().UnixNano()))[:16],
		Text: text, Author: author, CreatedAt: now(), UpdatedAt: now(),
	}
	explanation.ManualNotes = append(explanation.ManualNotes, note)
	explanation.UpdatedAt = now()
	s.appendEvent("note", "新增人工说明", map[string]string{"symbol": symbolID, "note": note.ID})
	if err := s.store.Save(s.state); err != nil {
		return nil, err
	}
	return cloneExplanation(explanation), nil
}

func (s *Service) DeleteManualNote(symbolID, noteID string) (*domain.Explanation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	explanation := s.state.Explanations[symbolID]
	if explanation == nil {
		return nil, ErrSymbolNotFound
	}
	for index, note := range explanation.ManualNotes {
		if note.ID == noteID {
			explanation.ManualNotes = append(explanation.ManualNotes[:index], explanation.ManualNotes[index+1:]...)
			explanation.UpdatedAt = now()
			s.appendEvent("note", "删除人工说明", map[string]string{"symbol": symbolID, "note": noteID})
			if err := s.store.Save(s.state); err != nil {
				return nil, err
			}
			return cloneExplanation(explanation), nil
		}
	}
	return nil, errors.New("manual note not found")
}

func (s *Service) currentSymbol(symbolID string) (domain.Symbol, *domain.Snapshot, error) {
	if s.state.Snapshot == nil {
		return domain.Symbol{}, nil, ErrSymbolNotFound
	}
	for _, symbol := range s.state.Snapshot.Graph.Symbols {
		if symbol.ID == symbolID {
			return symbol, s.state.Snapshot, nil
		}
	}
	return domain.Symbol{}, nil, ErrSymbolNotFound
}

func firstReason(reason string) string {
	if strings.TrimSpace(reason) == "" {
		return "重新生成"
	}
	return reason
}

func cacheHitLabel(hit bool) string {
	if hit {
		return "hit"
	}
	return "miss"
}

func cloneExplanation(explanation *domain.Explanation) *domain.Explanation {
	if explanation == nil {
		return nil
	}
	copy := *explanation
	copy.ManualNotes = append([]domain.ManualNote(nil), explanation.ManualNotes...)
	copy.History = append([]domain.ExplanationVersion(nil), explanation.History...)
	if explanation.Auto != nil {
		auto := *explanation.Auto
		auto.Caveats = append([]string(nil), explanation.Auto.Caveats...)
		copy.Auto = &auto
	}
	return &copy
}
