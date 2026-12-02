package service

import (
	"fmt"
	"sort"

	"branchd/internal/domain"
	"branchd/internal/graph"
)

// MergeRequest selects a source branch to merge into a target branch.
type MergeRequest struct {
	SourceID string
	TargetID string
}

// MergePreview is returned before a merge is finalized.
type MergePreview struct {
	Merge      *domain.MergeEdge      `json:"merge"`
	BaseBranch *domain.Branch         `json:"baseBranch"`
	Analysis   graph.ConflictAnalysis `json:"analysis"`
}

// StartMerge computes the merge base, detects shared tool side effects and
// persists any conflicts to conflicts.json plus a pending merge edge.
func (s *Service) StartMerge(sessionID string, req MergeRequest) (*MergePreview, error) {
	if req.SourceID == req.TargetID {
		return nil, fmt.Errorf("cannot merge a branch into itself")
	}
	source, err := s.branch(req.SourceID)
	if err != nil {
		return nil, err
	}
	target, err := s.branch(req.TargetID)
	if err != nil {
		return nil, err
	}
	if source.SessionID != sessionID || target.SessionID != sessionID {
		return nil, fmt.Errorf("both branches must belong to session %s", sessionID)
	}

	gr := graph.New(s.store.Branches.All(), s.store.Merges.All())
	baseID, _, ok := gr.MergeBase(req.SourceID, req.TargetID)
	if !ok {
		return nil, fmt.Errorf("branches have no common ancestor")
	}
	base, _ := s.branch(baseID)

	merge := &domain.MergeEdge{
		ID:        domain.NewID("merge"),
		SessionID: sessionID,
		SourceID:  req.SourceID,
		TargetID:  req.TargetID,
		BaseID:    baseID,
		Status:    "pending",
	}
	analysis := gr.AnalyzeMerge(
		req.SourceID, req.TargetID, baseID, merge.ID, sessionID,
		s.store.ToolCalls.All(),
	)

	conflictIDs := make([]string, 0, len(analysis.Conflicts))
	for _, conflict := range analysis.Conflicts {
		if err := s.store.Conflicts.Add(conflict); err != nil {
			return nil, err
		}
		conflictIDs = append(conflictIDs, conflict.ID)
	}
	merge.ConflictIDs = conflictIDs
	if len(conflictIDs) > 0 {
		merge.Status = "conflicted"
	} else {
		merge.Status = "ready"
	}
	if err := s.store.Merges.Add(*merge); err != nil {
		return nil, err
	}
	return &MergePreview{Merge: merge, BaseBranch: base, Analysis: analysis}, nil
}

// ResolveConflict applies a chosen resolution: source, target or custom.
// Resolved values are recorded as a new side effect on the target branch.
func (s *Service) ResolveConflict(conflictID, resolution, customValue string) (*domain.MergeConflict, error) {
	conflict, ok := s.store.Conflicts.Find(func(c *domain.MergeConflict) bool {
		return c.ID == conflictID
	})
	if !ok {
		return nil, fmt.Errorf("conflict %s not found", conflictID)
	}
	if conflict.ResolvedAt != nil {
		return conflict, nil
	}
	switch resolution {
	case "source", "target", "custom":
	default:
		return nil, fmt.Errorf("resolution must be source, target or custom")
	}
	value := customValue
	switch resolution {
	case "source":
		value = conflict.SourceValue
	case "target":
		value = conflict.TargetValue
	}

	now := s.now().UTC()
	effect := domain.SideEffect{
		ID:        domain.NewID("eff"),
		Kind:      "file_write",
		Target:    conflict.Target,
		EffectKey: conflict.EffectKey,
		Content:   value,
		Replayed:  true,
		CreatedAt: now,
	}
	call := domain.ToolCall{
		ID:          domain.NewID("call"),
		BranchID:    conflict.TargetBranchID,
		Tool:        "merge.resolve",
		Arguments:   map[string]any{"conflictId": conflict.ID, "resolution": resolution},
		Status:      "succeeded",
		CreatedAt:   now,
		SideEffects: []domain.SideEffect{effect},
	}
	call.SideEffects[0].ToolCallID = call.ID
	if err := s.store.ToolCalls.Add(call); err != nil {
		return nil, err
	}

	err := s.store.Conflicts.Update(func(c *domain.MergeConflict) bool {
		return c.ID == conflictID
	}, func(c *domain.MergeConflict) {
		c.Resolution = resolution
		c.CustomValue = customValue
		c.ResolvedAt = &now
	})
	if err != nil {
		return nil, err
	}
	conflict.Resolution = resolution
	conflict.CustomValue = customValue
	conflict.ResolvedAt = &now
	return conflict, nil
}

// CompleteMerge finalizes a merge once every conflict has been resolved.
func (s *Service) CompleteMerge(mergeID string) (*domain.MergeEdge, error) {
	merge, ok := s.store.Merges.Find(func(m *domain.MergeEdge) bool {
		return m.ID == mergeID
	})
	if !ok {
		return nil, fmt.Errorf("merge %s not found", mergeID)
	}
	if merge.Status == "resolved" {
		return merge, nil
	}
	conflicts := s.store.Conflicts.Filter(func(c *domain.MergeConflict) bool {
		return c.MergeID == mergeID
	})
	for _, conflict := range conflicts {
		if conflict.ResolvedAt == nil {
			return nil, fmt.Errorf("merge %s still has unresolved conflict %s", mergeID, conflict.ID)
		}
	}
	now := s.now().UTC()
	err := s.store.Merges.Update(func(m *domain.MergeEdge) bool {
		return m.ID == mergeID
	}, func(m *domain.MergeEdge) {
		m.Status = "resolved"
		m.ResolvedAt = &now
	})
	if err != nil {
		return nil, err
	}
	merge.Status = "resolved"
	merge.ResolvedAt = &now
	return merge, nil
}

// BranchSideEffect is one effect row shown on the compare page.
type BranchSideEffect struct {
	EffectKey string `json:"effectKey"`
	Target    string `json:"target"`
	Kind      string `json:"kind"`
	Content   string `json:"content"`
	BranchID  string `json:"branchId"`
}

// BranchComparison is the side-by-side diff payload for the compare page.
type BranchComparison struct {
	SessionID      string                 `json:"sessionId"`
	Source         domain.Branch          `json:"source"`
	Target         domain.Branch          `json:"target"`
	Base           *domain.Branch         `json:"base,omitempty"`
	SourceMessages []domain.Message       `json:"sourceMessages"`
	TargetMessages []domain.Message       `json:"targetMessages"`
	SourceEffects  []BranchSideEffect     `json:"sourceEffects"`
	TargetEffects  []BranchSideEffect     `json:"targetEffects"`
	Conflicts      []domain.MergeConflict `json:"conflicts"`
	ConfigDiff     ConfigDiff             `json:"configDiff"`
}

// ConfigDiff highlights immutable per-branch model configuration differences.
type ConfigDiff struct {
	Source domain.ModelConfig `json:"source"`
	Target domain.ModelConfig `json:"target"`
	Same   bool               `json:"same"`
}

// CompareBranches builds the full compare payload used by the web page.
func (s *Service) CompareBranches(sourceID, targetID string) (*BranchComparison, error) {
	source, err := s.branch(sourceID)
	if err != nil {
		return nil, err
	}
	target, err := s.branch(targetID)
	if err != nil {
		return nil, err
	}
	gr := graph.New(s.store.Branches.All(), s.store.Merges.All())
	comparison := &BranchComparison{
		SessionID:      source.SessionID,
		Source:         *source,
		Target:         *target,
		SourceMessages: []domain.Message{},
		TargetMessages: []domain.Message{},
		SourceEffects:  []BranchSideEffect{},
		TargetEffects:  []BranchSideEffect{},
		Conflicts:      []domain.MergeConflict{},
		ConfigDiff: ConfigDiff{
			Source: source.ModelConfig,
			Target: target.ModelConfig,
			Same:   source.ModelConfig.Equal(target.ModelConfig),
		},
	}
	if baseID, _, ok := gr.MergeBase(sourceID, targetID); ok {
		comparison.Base, _ = s.branch(baseID)
	}

	comparison.SourceMessages = s.branchMessages(sourceID)
	comparison.TargetMessages = s.branchMessages(targetID)

	toolCalls := s.store.ToolCalls.All()
	comparison.SourceEffects = summarizeEffects(gr, sourceID, toolCalls)
	comparison.TargetEffects = summarizeEffects(gr, targetID, toolCalls)

	comparison.Conflicts = s.store.Conflicts.Filter(func(c *domain.MergeConflict) bool {
		return c.SourceBranchID == sourceID && c.TargetBranchID == targetID
	})
	sort.Slice(comparison.Conflicts, func(i, j int) bool {
		return comparison.Conflicts[i].CreatedAt.Before(comparison.Conflicts[j].CreatedAt)
	})
	return comparison, nil
}

func summarizeEffects(gr *graph.Graph, branchID string, calls []domain.ToolCall) []BranchSideEffect {
	latest := map[string]graph.SideEffectSummary{}
	for key, summary := range gr.EffectsForBranch(branchID, calls) {
		latest[key] = summary
	}
	keys := make([]string, 0, len(latest))
	for key := range latest {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]BranchSideEffect, 0, len(keys))
	for _, key := range keys {
		summary := latest[key]
		out = append(out, BranchSideEffect{
			EffectKey: summary.EffectKey,
			Target:    summary.Target,
			Kind:      summary.Kind,
			Content:   summary.Content,
			BranchID:  summary.BranchID,
		})
	}
	return out
}

// ListMerges returns merge edges of a session, newest first.
func (s *Service) ListMerges(sessionID string) []domain.MergeEdge {
	merges := s.store.Merges.Filter(func(m *domain.MergeEdge) bool {
		return m.SessionID == sessionID
	})
	sort.Slice(merges, func(i, j int) bool {
		return merges[i].CreatedAt.After(merges[j].CreatedAt)
	})
	return merges
}

// ListConflicts returns conflicts, optionally filtered by merge.
func (s *Service) ListConflicts(mergeID string) []domain.MergeConflict {
	return s.store.Conflicts.Filter(func(c *domain.MergeConflict) bool {
		return mergeID == "" || c.MergeID == mergeID
	})
}
