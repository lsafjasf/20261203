package main

import (
	"fmt"
	"time"
)

// 本文件负责从 JSON 配置解析制度版本、审批权限，并构造不可变引用快照。

func policyKey(policyID, version string) string {
	return policyID + "@" + version
}

func (s *Store) findPolicyVersionLocked(policyID, version string) *PolicyVersion {
	for i := range s.cfg.Policies.Policies {
		pv := &s.cfg.Policies.Policies[i]
		if pv.ID == policyID && pv.Version == version {
			return pv
		}
	}
	return nil
}

func (s *Store) findAuthorityLocked(id string) *ApprovalAuthority {
	for i := range s.cfg.Policies.ApprovalAuthorities {
		a := &s.cfg.Policies.ApprovalAuthorities[i]
		if a.ID == id {
			return a
		}
	}
	return nil
}

// effectiveStatus 返回运行时状态覆盖后的版本状态（换版会写入 override）。
func (s *Store) effectiveStatusLocked(pv PolicyVersion) string {
	if st, ok := s.state.PolicyStatus[policyKey(pv.ID, pv.Version)]; ok && st != "" {
		return st
	}
	return pv.Status
}

func (s *Store) currentPolicyLocked() *PolicyVersion {
	return s.findPolicyVersionLocked(s.state.Registry.PolicyID, s.state.Registry.PolicyVersion)
}

func (s *Store) currentAuthorityLocked() *ApprovalAuthority {
	return s.findAuthorityLocked(s.state.Registry.ApprovalAuthorityID)
}

// nextScheduledPolicyLocked 返回同族中状态为 scheduled 的下一版本（模拟换版目标）。
func (s *Store) nextScheduledPolicyLocked(policyID string) *PolicyVersion {
	for i := range s.cfg.Policies.Policies {
		pv := &s.cfg.Policies.Policies[i]
		if pv.ID == policyID && s.effectiveStatusLocked(*pv) == "scheduled" {
			return pv
		}
	}
	return nil
}

// switchableAuthorityLocked 返回除当前权限外、可切换的有效审批权限。
func (s *Store) switchableAuthorityLocked(currentID string) *ApprovalAuthority {
	for i := range s.cfg.Policies.ApprovalAuthorities {
		a := &s.cfg.Policies.ApprovalAuthorities[i]
		if a.ID != currentID && a.Status == "active" {
			return a
		}
	}
	return nil
}

// buildRefLocked 继承当前制度版本、生效期、审批权限与审批有效期，生成引用快照。
func (s *Store) buildRefLocked() (RefSnapshot, error) {
	pv := s.currentPolicyLocked()
	if pv == nil {
		return RefSnapshot{}, fmt.Errorf("当前制度版本 %s@%s 在 policies.json 中不存在",
			s.state.Registry.PolicyID, s.state.Registry.PolicyVersion)
	}
	auth := s.currentAuthorityLocked()
	if auth == nil {
		return RefSnapshot{}, fmt.Errorf("当前审批权限 %s 在 policies.json 中不存在",
			s.state.Registry.ApprovalAuthorityID)
	}
	clause := ""
	if len(pv.ClauseReferences) > 0 {
		clause = pv.ClauseReferences[0].Clause
	}
	return RefSnapshot{
		PolicyID:              pv.ID,
		PolicyCode:            pv.Code,
		PolicyTitle:           pv.Title,
		PolicyVersion:         pv.Version,
		EffectiveFrom:         pv.EffectiveFrom,
		EffectiveTo:           pv.EffectiveTo,
		ExceptionValidityDays: pv.ExceptionValidityDays,
		Clause:                clause,
		AuthorityID:           auth.ID,
		AuthorityName:         auth.Name,
		AuthorityCode:         auth.Code,
		ApproverRole:          auth.ApproverRole,
		AuthorityLevels:       append([]string(nil), auth.Levels...),
		AuthorityValidFrom:    auth.ValidFrom,
		AuthorityValidTo:      auth.ValidTo,
		SnapshotAt:            nowRFC(),
	}, nil
}

// validatePolicyReference 强制例外申请引用制度版本与生效期。
func validatePolicyReference(ref RefSnapshot) error {
	if ref.PolicyVersion == "" {
		return badRequest("例外申请必须引用制度版本（policyVersion 不能为空）")
	}
	if ref.EffectiveFrom == "" || ref.EffectiveTo == "" {
		return badRequest("例外申请必须引用制度生效期（effectiveFrom/effectiveTo 不能为空）")
	}
	if _, err := time.Parse("2006-01-02", ref.EffectiveFrom); err != nil {
		return badRequest("制度生效期起格式应为 YYYY-MM-DD：%s", ref.EffectiveFrom)
	}
	if _, err := time.Parse("2006-01-02", ref.EffectiveTo); err != nil {
		return badRequest("制度生效期止格式应为 YYYY-MM-DD：%s", ref.EffectiveTo)
	}
	if ref.ExceptionValidityDays <= 0 {
		return badRequest("制度版本缺少审批有效期（exceptionValidityDays 必须为正数）")
	}
	return nil
}

func (s *Store) conditionByTriggerLocked(trigger string) *ReviewCondition {
	for i := range s.cfg.Conditions.Conditions {
		c := &s.cfg.Conditions.Conditions[i]
		if c.Trigger == trigger && c.Enabled {
			return c
		}
	}
	return nil
}

func conditionAppliesTo(c *ReviewCondition, target string) bool {
	for _, t := range c.AppliesTo {
		if t == target {
			return true
		}
	}
	return false
}

func (s *Store) findDraftLocked(id string) *Draft {
	for _, d := range s.state.Drafts {
		if d.ID == id {
			return d
		}
	}
	return nil
}

func (s *Store) findApplicationLocked(id string) *Application {
	for _, a := range s.state.Applications {
		if a.ID == id {
			return a
		}
	}
	return nil
}

func (s *Store) findExceptionLocked(id string) *Exception {
	for _, e := range s.state.Exceptions {
		if e.ID == id {
			return e
		}
	}
	return nil
}

func (s *Store) findReviewLocked(id string) *ReviewCase {
	for _, r := range s.state.Reviews {
		if r.ID == id {
			return r
		}
	}
	return nil
}
