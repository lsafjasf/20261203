package service

import (
	"fmt"
	"strings"

	"appealguard/internal/domain"
	"appealguard/internal/moderation"
)

// RollbackRequest moves the active rule-version pointer. ToVersion empty rolls
// back to the previous published version in the catalog order.
type RollbackRequest struct {
	Actor     string `json:"actor"`
	ToVersion string `json:"toVersion"`
	Reason    string `json:"reason"`
}

// RollbackRules switches the active rule version. It only appends a rollback
// record and changes the pointer: bound rule versions on original outputs and
// appeals, their decision history and revocation records are never rewritten.
func (s *Service) RollbackRules(req RollbackRequest) (*RuleView, error) {
	actor := orDefault(req.Actor, "admin")
	rf := s.store.Rules()

	target := strings.TrimSpace(req.ToVersion)
	if target == "" {
		// Default: previous catalog version relative to the active one.
		var active string
		_ = s.store.View(func(st *domain.State) error { active = st.ActiveRuleVersion; return nil })
		idx := -1
		for i, v := range rf.Versions {
			if v.Version == active {
				idx = i
				break
			}
		}
		if idx <= 0 {
			return nil, fmt.Errorf("%w: no previous rule version to roll back to", domain.ErrBadRequest)
		}
		target = rf.Versions[idx-1].Version
	}

	if _, err := moderation.Version(rf, target); err != nil {
		return nil, err
	}

	var view *RuleView
	rollbackID := s.store.NextID("RB")
	err := s.store.Update(func(st *domain.State) error {
		if st.ActiveRuleVersion == target {
			return fmt.Errorf("%w: rule version %q is already active", domain.ErrBadRequest, target)
		}
		record := domain.RollbackRecord{
			ID:          rollbackID,
			FromVersion: st.ActiveRuleVersion,
			ToVersion:   target,
			Actor:       actor,
			Reason:      strings.TrimSpace(req.Reason),
			CreatedAt:   s.now().UTC(),
		}
		st.Rollbacks = append(st.Rollbacks, record)
		st.ActiveRuleVersion = target
		view = &RuleView{
			Catalog:        rf,
			ActiveVersion:  target,
			Revocations:    st.Revocations,
			Rollbacks:      append([]domain.RollbackRecord(nil), st.Rollbacks...),
			EffectiveRules: moderation.EffectiveRules(rf, target, st.Revocations),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.store.AppendAudit("rules.rollback", actor, map[string]any{
		"toVersion": target, "reason": req.Reason,
	})
	return view, nil
}

// Reset clears runtime state and re-seeds the demo dataset.
func (s *Service) Reset() error {
	if err := s.store.Reset(); err != nil {
		return err
	}
	return s.SeedIfEmpty(true)
}
