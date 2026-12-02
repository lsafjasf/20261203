package main

import (
	"fmt"
	"strings"
)

// ControlEventInput 模拟外部变化事件：制度换版、审批权限调整、风险越限、范围扩大、定期复审。
type ControlEventInput struct {
	Type        string   `json:"type"`
	PolicyID    string   `json:"policyId,omitempty"`
	Version     string   `json:"version,omitempty"`
	AuthorityID string   `json:"authorityId,omitempty"`
	ExceptionID string   `json:"exceptionId,omitempty"`
	Reason      string   `json:"reason,omitempty"`
	Metric      string   `json:"metric,omitempty"`
	Value       *float64 `json:"value,omitempty"`
	Actor       string   `json:"actor,omitempty"`
}

// ControlResult 汇总一次变化事件的影响面。
type ControlResult struct {
	Trigger       string          `json:"trigger"`
	Message       string          `json:"message"`
	NewRegistry   CurrentRegistry `json:"newRegistry"`
	Invalidated   []string        `json:"invalidatedDrafts"`
	Recomputed    []string        `json:"recomputedDrafts"`
	ReviewsOpened []string        `json:"reviewsOpened"`
	Skipped       []string        `json:"skipped"`
}

// ApplyControlEvent 处理政策/权限/条件变化：
//  1. 政策版本或审批权限变化 -> 未提交草稿失效、按新引用重算替代方案、保留 OriginalRef；
//  2. 所有触发条件（含换版/权限变化）-> 对匹配的已批准例外开启复审，状态置为 re_review；
//  3. 风险/范围/定期事件 -> 直接开启复审。
func (s *Store) ApplyControlEvent(in ControlEventInput) (*ControlResult, error) {
	trigger := strings.TrimSpace(in.Type)
	if trigger == "" {
		return nil, badRequest("缺少事件类型 type")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	cond := s.conditionByTriggerLocked(trigger)
	if cond == nil {
		return nil, badRequest("未知或未启用的触发条件：%s（见 data/review_conditions.json）", trigger)
	}

	result := &ControlResult{Trigger: trigger, NewRegistry: s.state.Registry,
		Invalidated: []string{}, Recomputed: []string{}, ReviewsOpened: []string{}, Skipped: []string{}}
	payload := map[string]any{}
	if in.Reason != "" {
		payload["reason"] = in.Reason
	}
	if in.Metric != "" {
		payload["metric"] = in.Metric
	}
	if in.Value != nil {
		payload["value"] = *in.Value
	}
	if in.Actor != "" {
		payload["actor"] = in.Actor
	}

	switch trigger {
	case "policy_version_changed":
		if err := s.applyPolicyVersionChangeLocked(in, result, payload); err != nil {
			return nil, err
		}
	case "approval_authority_changed":
		if err := s.applyAuthorityChangeLocked(in, result, payload); err != nil {
			return nil, err
		}
	case "risk_threshold", "scope_expanded", "scheduled_review":
		if err := s.applyConditionEventLocked(in, cond, result, payload); err != nil {
			return nil, err
		}
	default:
		return nil, badRequest("不支持的事件类型：%s", trigger)
	}

	result.NewRegistry = s.state.Registry
	s.addAuditLocked("control."+trigger, result.Message, map[string]any{
		"invalidatedDrafts": result.Invalidated,
		"recomputedDrafts":  result.Recomputed,
		"reviewsOpened":     result.ReviewsOpened,
		"registry":          s.state.Registry,
	})
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Store) applyPolicyVersionChangeLocked(in ControlEventInput, result *ControlResult, payload map[string]any) error {
	policyID := firstNonEmpty(in.PolicyID, s.state.Registry.PolicyID)
	var target *PolicyVersion
	if in.Version != "" {
		target = s.findPolicyVersionLocked(policyID, in.Version)
		if target == nil {
			return badRequest("policies.json 中找不到制度版本 %s@%s", policyID, in.Version)
		}
	} else {
		target = s.nextScheduledPolicyLocked(policyID)
		if target == nil {
			return conflict("制度 %s 没有可发布的 scheduled 新版本", policyID)
		}
	}
	oldVersion := s.state.Registry.PolicyVersion
	if target.Version == oldVersion {
		return conflict("当前制度版本已是 %s，无需换版", target.Version)
	}

	for i := range s.cfg.Policies.Policies {
		pv := &s.cfg.Policies.Policies[i]
		if pv.ID != policyID {
			continue
		}
		if pv.Version == target.Version {
			s.state.PolicyStatus[policyKey(pv.ID, pv.Version)] = "active"
		} else if s.effectiveStatusLocked(*pv) == "active" {
			s.state.PolicyStatus[policyKey(pv.ID, pv.Version)] = "superseded"
		}
	}
	s.state.Registry.PolicyID = policyID
	s.state.Registry.PolicyVersion = target.Version

	newRef, err := s.buildRefLocked()
	if err != nil {
		return err
	}
	reason := fmt.Sprintf("制度版本由 %s 变更为 %s（生效期 %s ~ %s）",
		oldVersion, target.Version, target.EffectiveFrom, target.EffectiveTo)
	if in.Reason != "" {
		reason = in.Reason
	}
	result.Message = fmt.Sprintf("制度换版 %s → %s：%d 个草稿失效并重算替代方案，%d 个已批准例外进入复审",
		oldVersion, target.Version, 0, 0) // 计数在扇出后回填
	payload["fromVersion"] = oldVersion
	payload["toVersion"] = target.Version

	s.invalidateDraftsLocked(result, newRef, "制度版本换版", func(d *Draft) bool {
		return d.Ref.PolicyVersion != target.Version
	}, func(d *Draft) string {
		return fmt.Sprintf("制度版本变化：%s → %s（%s 生效期 %s ~ %s），草稿继承的制度引用已失效",
			d.Ref.PolicyVersion, target.Version, target.Code, target.EffectiveFrom, target.EffectiveTo)
	})
	s.markApplicationsStaleLocked(func(a *Application) bool {
		return a.PolicyReference.PolicyVersion != target.Version
	}, fmt.Sprintf("申请提交后制度换版 %s → %s；申请保留提交时的引用快照作为审批依据，审批通过后将按复审条件跟踪变化",
		oldVersion, target.Version))

	ids := s.openReviewsForTriggerLocked("policy_version_changed",
		fmt.Sprintf("所引用制度已换版至 %s：%s", target.Version, reason), payload,
		func(e *Exception) bool { return e.PolicyReference.PolicyID == policyID })
	result.ReviewsOpened = append(result.ReviewsOpened, ids...)

	result.Message = fmt.Sprintf("制度换版 %s → %s：%d 个草稿失效并重算替代方案（原引用保留），%d 个已批准例外触发复审",
		oldVersion, target.Version, len(result.Invalidated), len(result.ReviewsOpened))
	return nil
}

func (s *Store) applyAuthorityChangeLocked(in ControlEventInput, result *ControlResult, payload map[string]any) error {
	var target *ApprovalAuthority
	if in.AuthorityID != "" {
		target = s.findAuthorityLocked(in.AuthorityID)
		if target == nil {
			return badRequest("policies.json 中找不到审批权限 %s", in.AuthorityID)
		}
	} else {
		target = s.switchableAuthorityLocked(s.state.Registry.ApprovalAuthorityID)
		if target == nil {
			return conflict("没有可切换的审批权限主体")
		}
	}
	old := s.currentAuthorityLocked()
	if old != nil && target.ID == old.ID {
		return conflict("当前审批权限已是「%s」，无需切换", target.Name)
	}
	oldID := s.state.Registry.ApprovalAuthorityID
	oldName := oldID
	if old != nil {
		oldName = old.Name
	}
	s.state.Registry.ApprovalAuthorityID = target.ID

	newRef, err := s.buildRefLocked()
	if err != nil {
		return err
	}
	payload["fromAuthorityId"] = oldID
	payload["toAuthorityId"] = target.ID

	s.invalidateDraftsLocked(result, newRef, "审批权限变更", func(d *Draft) bool {
		return d.Ref.AuthorityID != target.ID
	}, func(d *Draft) string {
		return fmt.Sprintf("审批权限变化：「%s」→「%s」（审批层级 %s），草稿继承的审批有效期与权限快照需重新确认",
			d.Ref.AuthorityName, target.Name, strings.Join(target.Levels, " / "))
	})
	s.markApplicationsStaleLocked(func(a *Application) bool {
		return a.PolicyReference.AuthorityID != target.ID
	}, fmt.Sprintf("申请提交后审批权限由「%s」调整为「%s」；申请冻结的权限快照保留，审批需由当前权限链确认",
		oldName, target.Name))

	ids := s.openReviewsForTriggerLocked("approval_authority_changed",
		fmt.Sprintf("审批权限由「%s」调整为「%s」（层级 %s）", oldName, target.Name, strings.Join(target.Levels, " / ")),
		payload, func(e *Exception) bool { return e.PolicyReference.AuthorityID == oldID })
	result.ReviewsOpened = append(result.ReviewsOpened, ids...)

	result.Message = fmt.Sprintf("审批权限变更为「%s」：%d 个草稿失效并重算替代方案（原引用保留），%d 个已批准例外触发复审",
		target.Name, len(result.Invalidated), len(result.ReviewsOpened))
	return nil
}

// invalidateDraftsLocked 标记匹配的未提交草稿失效，挂载建议引用并重算替代方案。
func (s *Store) invalidateDraftsLocked(result *ControlResult, newRef RefSnapshot, trigger string,
	match func(d *Draft) bool, reasonOf func(d *Draft) string) {
	for _, d := range s.state.Drafts {
		if d.Status == "submitted" {
			continue
		}
		if !match(d) {
			continue
		}
		reason := reasonOf(d)
		d.Status = "stale"
		if !containsString(d.StaleReasons, reason) {
			d.StaleReasons = append(d.StaleReasons, reason)
		}
		suggested := newRef
		d.SuggestedRef = &suggested
		s.recomputeAlternativesLocked(d, newRef, trigger)
		d.UpdatedAt = nowRFC()
		appendHistory(&d.History, s, "stale", reason+"；草稿已失效，替代方案已按新引用重算，原引用保留在 originalRef")
		result.Invalidated = append(result.Invalidated, d.ID)
		result.Recomputed = append(result.Recomputed, d.ID)
	}
}

func (s *Store) applyConditionEventLocked(in ControlEventInput, cond *ReviewCondition, result *ControlResult, payload map[string]any) error {
	if in.ExceptionID != "" {
		e := s.findExceptionLocked(in.ExceptionID)
		if e == nil {
			return notFound("例外不存在：%s", in.ExceptionID)
		}
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		reason = cond.Description
	}
	ids := s.openReviewsForTriggerLocked(cond.Trigger, reason, payload, func(e *Exception) bool {
		if !conditionAppliesTo(cond, "approved_exception") {
			return false
		}
		if in.ExceptionID != "" && e.ID != in.ExceptionID {
			return false
		}
		return e.Status == "active"
	})
	result.ReviewsOpened = append(result.ReviewsOpened, ids...)
	result.Message = fmt.Sprintf("条件事件「%s」：%d 个已批准例外触发复审（复审通过前中止有效）", cond.Name, len(ids))
	return nil
}

// openReviewsForTriggerLocked 为匹配且没有同触发未决复审的例外创建复审任务。
func (s *Store) openReviewsForTriggerLocked(trigger, reason string, payload map[string]any,
	match func(e *Exception) bool) []string {
	cond := s.conditionByTriggerLocked(trigger)
	created := []string{}
	for _, e := range s.state.Exceptions {
		if !match(e) {
			continue
		}
		if s.hasOpenReviewLocked(e.ID, trigger) {
			continue
		}
		ref := e.PolicyReference
		rv := &ReviewCase{
			ID:            s.nextID("RV"),
			ExceptionID:   e.ID,
			ApplicationID: e.ApplicationID,
			Trigger:       trigger,
			ConditionID:   cond.ID,
			ConditionName: cond.Name,
			Reason:        reason,
			EventPayload:  cloneMap(payload),
			ReviewRef:     &ref,
			Status:        "open",
			CreatedAt:     nowRFC(),
		}
		s.state.Reviews = append(s.state.Reviews, rv)
		e.ReviewIDs = append(e.ReviewIDs, rv.ID)
		e.Status = "re_review"
		e.UpdatedAt = nowRFC()
		appendHistory(&e.History, s, "review_opened", fmt.Sprintf(
			"触发复审条件「%s」（%s）：%s；例外中止有效，等待复审裁决。", cond.Name, cond.ID, reason))
		created = append(created, rv.ID)
	}
	return created
}

func (s *Store) hasOpenReviewLocked(exceptionID, trigger string) bool {
	for _, rv := range s.state.Reviews {
		if rv.ExceptionID == exceptionID && rv.Trigger == trigger && rv.Status == "open" {
			return true
		}
	}
	return false
}

func cloneMap(in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// markApplicationsStaleLocked 标记提交后遭遇政策/权限变化的待审批申请（引用快照不被改写）。
func (s *Store) markApplicationsStaleLocked(match func(*Application) bool, reason string) {
	for _, a := range s.state.Applications {
		if a.Status != "submitted" || !match(a) {
			continue
		}
		a.ReferenceStale = true
		if !containsString(a.StaleReasons, reason) {
			a.StaleReasons = append(a.StaleReasons, reason)
		}
		appendHistory(&a.History, s, "reference_stale", reason)
	}
}

// Reset 恢复到 JSON 配置声明的初始注册表并清空运行时数据。
func (s *Store) Reset() (*State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = FreshState(s.cfg)
	s.addAuditLocked("system.reset", "演示数据已重置为 data/ JSON 配置的初始状态", nil)
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return cloneJSON(s.state), nil
}

// ExpireCheck 将超过审批有效期的生效例外标记为 expired。
func (s *Store) ExpireCheck() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	today := todayDate()
	expired := []string{}
	for _, e := range s.state.Exceptions {
		if e.Status == "active" && e.ValidUntil != "" && e.ValidUntil < today {
			e.Status = "expired"
			e.UpdatedAt = nowRFC()
			appendHistory(&e.History, s, "expired", fmt.Sprintf("审批有效期已于 %s 届满，例外失效", e.ValidUntil))
			expired = append(expired, e.ID)
		}
	}
	if len(expired) > 0 {
		s.addAuditLocked("exception.expired", fmt.Sprintf("%d 个例外超过审批有效期", len(expired)), map[string]any{"expired": expired})
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}
	return expired, nil
}
