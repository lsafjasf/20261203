package graph

import (
	"branchd/internal/domain"
)

// SideEffectSummary is one deduplicated effect over an effect key. When
// several tool calls touch the same key, only the latest effect per branch
// participates in the merge comparison.
type SideEffectSummary struct {
	EffectKey string `json:"effectKey"`
	Target    string `json:"target"`
	Kind      string `json:"kind"`
	Content   string `json:"content"`
	BranchID  string `json:"branchId"`
	EffectID  string `json:"effectId"`
}

// ConflictAnalysis is the result of comparing two branches against base.
type ConflictAnalysis struct {
	BaseBranchID   string                 `json:"baseBranchId"`
	SourceBranchID string                 `json:"sourceBranchId"`
	TargetBranchID string                 `json:"targetBranchId"`
	SharedKeys     []string               `json:"sharedKeys"`
	Conflicts      []domain.MergeConflict `json:"conflicts"`
	SourceOnly     []SideEffectSummary    `json:"sourceOnly"`
	TargetOnly     []SideEffectSummary    `json:"targetOnly"`
}

// EffectsForBranch collects the latest effect per (branch, effectKey),
// treating effects on ancestor branches as part of the branch itself.
func (g *Graph) EffectsForBranch(
	branchID string,
	toolCalls []domain.ToolCall,
) map[string]SideEffectSummary {
	ancestors := g.Ancestors(branchID)
	latest := map[string]SideEffectSummary{}
	ordered := make([]domain.ToolCall, 0, len(toolCalls))
	for _, call := range toolCalls {
		if !ancestors[call.BranchID] {
			continue
		}
		ordered = append(ordered, call)
	}
	sortToolCallsByTime(ordered)
	for _, call := range ordered {
		for _, effect := range call.SideEffects {
			latest[effect.EffectKey] = SideEffectSummary{
				EffectKey: effect.EffectKey,
				Target:    effect.Target,
				Kind:      effect.Kind,
				Content:   effect.Content,
				BranchID:  call.BranchID,
				EffectID:  effect.ID,
			}
		}
	}
	return latest
}

func sortToolCallsByTime(calls []domain.ToolCall) {
	for i := 1; i < len(calls); i++ {
		for j := i; j > 0 && calls[j].CreatedAt.Before(calls[j-1].CreatedAt); j-- {
			calls[j], calls[j-1] = calls[j-1], calls[j]
		}
	}
}

// AnalyzeMerge detects shared tool side effects between source and target
// relative to the merge base and materializes conflicts for persisted storage.
func (g *Graph) AnalyzeMerge(
	sourceID, targetID, baseID, mergeID, sessionID string,
	toolCalls []domain.ToolCall,
) ConflictAnalysis {
	base := g.EffectsForBranch(baseID, toolCalls)
	source := g.EffectsForBranch(sourceID, toolCalls)
	target := g.EffectsForBranch(targetID, toolCalls)

	analysis := ConflictAnalysis{
		BaseBranchID:   baseID,
		SourceBranchID: sourceID,
		TargetBranchID: targetID,
		SourceOnly:     []SideEffectSummary{},
		TargetOnly:     []SideEffectSummary{},
		Conflicts:      []domain.MergeConflict{},
	}

	seen := map[string]bool{}
	for key, sourceEffect := range source {
		seen[key] = true
		targetEffect, shared := target[key]
		if !shared {
			analysis.SourceOnly = append(analysis.SourceOnly, sourceEffect)
			continue
		}
		analysis.SharedKeys = append(analysis.SharedKeys, key)
		baseEffect, inBase := base[key]
		if inBase && sourceEffect.Content == baseEffect.Content &&
			targetEffect.Content == baseEffect.Content {
			continue
		}
		if sourceEffect.Content == targetEffect.Content {
			continue
		}
		analysis.Conflicts = append(analysis.Conflicts, domain.MergeConflict{
			ID:             domain.NewID("conf"),
			MergeID:        mergeID,
			SessionID:      sessionID,
			Kind:           "tool_side_effect",
			EffectKey:      key,
			Target:         sourceEffect.Target,
			SourceBranchID: sourceID,
			TargetBranchID: targetID,
			SourceValue:    sourceEffect.Content,
			TargetValue:    targetEffect.Content,
			Resolution:     "unresolved",
		})
	}
	for key, effect := range target {
		if !seen[key] {
			analysis.TargetOnly = append(analysis.TargetOnly, effect)
		}
	}
	return analysis
}
