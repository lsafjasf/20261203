package main

import (
	"fmt"
	"strings"
)

// CreateDraftInput 是新建例外草稿的请求体。
type CreateDraftInput struct {
	Title      string `json:"title"`
	Applicant  string `json:"applicant"`
	Department string `json:"department"`
	Topic      string `json:"topic"`
	Reason     string `json:"reason"`
	Scope      string `json:"scope"`
	Clause     string `json:"clause"`
	PolicyID   string `json:"policyId"`
}

// CreateDraft 创建草稿并继承当前制度版本、生效期、审批权限与审批有效期，
// 同时由本地 mock 生成替代方案与影响说明。
func (s *Store) CreateDraft(in CreateDraftInput) (*Draft, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Applicant = strings.TrimSpace(in.Applicant)
	in.Department = strings.TrimSpace(in.Department)
	in.Topic = strings.TrimSpace(in.Topic)
	in.Reason = strings.TrimSpace(in.Reason)
	in.Scope = strings.TrimSpace(in.Scope)
	switch {
	case in.Title == "":
		return nil, badRequest("请填写例外事项标题")
	case in.Applicant == "":
		return nil, badRequest("请填写申请人")
	case in.Department == "":
		return nil, badRequest("请填写申请部门")
	case in.Topic == "":
		return nil, badRequest("请选择业务主题")
	case in.Reason == "":
		return nil, badRequest("请填写例外理由")
	case in.Scope == "":
		return nil, badRequest("请填写例外范围（涉及人员 / 数据 / 操作）")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	ref, err := s.buildRefLocked()
	if err != nil {
		return nil, err
	}
	if in.PolicyID != "" && in.PolicyID != ref.PolicyID {
		return nil, badRequest("草稿只能继承当前制度族 %s，收到 %s", ref.PolicyID, in.PolicyID)
	}
	if !s.topicKnownLocked(in.Topic) {
		return nil, badRequest("未知业务主题：%s", in.Topic)
	}

	alts, note, source := s.alternativesLocked(ref.PolicyID, ref.PolicyVersion, in.Topic)
	if len(alts) == 0 {
		return nil, conflict("本地 mock 未返回替代方案：%s", source)
	}

	d := &Draft{
		ID:                s.nextID("DR"),
		Title:             in.Title,
		Applicant:         in.Applicant,
		Department:        in.Department,
		Topic:             in.Topic,
		Reason:            in.Reason,
		Scope:             in.Scope,
		Clause:            firstNonEmpty(in.Clause, ref.Clause),
		OriginalRef:       ref,
		Ref:               ref,
		ValidityDays:      ref.ExceptionValidityDays,
		PlannedValidUntil: dateAfterDays(ref.ExceptionValidityDays),
		Alternatives:      alts,
		ImpactNote:        note,
		MockSource:        source,
		Status:            "draft",
		History:           []HistoryEvent{},
		CreatedAt:         nowRFC(),
		UpdatedAt:         nowRFC(),
	}
	appendHistory(&d.History, s, "created", fmt.Sprintf(
		"创建草稿并继承制度 %s %s（生效期 %s ~ %s）、审批权限「%s」与审批有效期 %d 天；mock 生成 %d 项替代方案",
		ref.PolicyCode, ref.PolicyVersion, ref.EffectiveFrom, ref.EffectiveTo,
		ref.AuthorityName, ref.ExceptionValidityDays, len(alts)), in.Applicant)

	s.state.Drafts = append(s.state.Drafts, d)
	s.addAuditLocked("draft.created", "新建例外草稿 "+d.ID+"："+d.Title, map[string]any{
		"draftId": d.ID, "policyVersion": ref.PolicyVersion, "authorityId": ref.AuthorityID,
	})
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return cloneJSON(d), nil
}

func (s *Store) topicKnownLocked(topic string) bool {
	for _, t := range s.cfg.Mock.Topics {
		if t.ID == topic {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// recomputeAlternativesLocked 按给定引用的制度版本重算 mock 替代方案，
// 不修改 OriginalRef。调用方必须持有锁。
func (s *Store) recomputeAlternativesLocked(d *Draft, ref RefSnapshot, trigger string) {
	alts, note, source := s.alternativesLocked(ref.PolicyID, ref.PolicyVersion, d.Topic)
	d.Alternatives = alts
	d.ImpactNote = note
	d.MockSource = source
	d.RecomputedAt = nowRFC()
	appendHistory(&d.History, s, "alternatives_recomputed", fmt.Sprintf(
		"因 %s 按制度 %s 重算替代方案 %d 项（来源 %s）；原引用 %s %s 保留不变",
		trigger, ref.PolicyVersion, len(alts), source, d.OriginalRef.PolicyCode, d.OriginalRef.PolicyVersion), "")
}

// RebaseDraft 让失效草稿改用最新制度/权限引用；OriginalRef 始终保留。
func (s *Store) RebaseDraft(id, actor string) (*Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.findDraftLocked(id)
	if d == nil {
		return nil, notFound("草稿不存在：%s", id)
	}
	if d.Status == "submitted" {
		return nil, conflict("草稿已提交（%s），不能再重新引用", d.ApplicationID)
	}
	ref, err := s.buildRefLocked()
	if err != nil {
		return nil, err
	}
	wasStale := d.Status == "stale"
	d.Ref = ref
	d.SuggestedRef = nil
	d.StaleReasons = nil
	d.RebasedAt = nowRFC()
	d.ValidityDays = ref.ExceptionValidityDays
	d.PlannedValidUntil = dateAfterDays(ref.ExceptionValidityDays)
	d.UpdatedAt = nowRFC()
	d.Status = "rebased"
	s.recomputeAlternativesLocked(d, ref, "rebase")
	appendHistory(&d.History, s, "rebased", fmt.Sprintf(
		"重新引用最新制度 %s %s（生效期 %s ~ %s）与审批权限「%s」；原始引用 %s %s 仍保留在 originalRef",
		ref.PolicyCode, ref.PolicyVersion, ref.EffectiveFrom, ref.EffectiveTo,
		ref.AuthorityName, d.OriginalRef.PolicyCode, d.OriginalRef.PolicyVersion), actor)
	s.addAuditLocked("draft.rebased", "草稿 "+d.ID+" 重新引用 "+ref.PolicyVersion, map[string]any{
		"draftId": d.ID, "wasStale": wasStale, "newVersion": ref.PolicyVersion,
	})
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return cloneJSON(d), nil
}

// SubmitDraft 把草稿提交为例外申请；申请快照必须包含制度版本与生效期。
func (s *Store) SubmitDraft(id, actor string) (*Application, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.findDraftLocked(id)
	if d == nil {
		return nil, notFound("草稿不存在：%s", id)
	}
	switch d.Status {
	case "stale":
		return nil, conflict("草稿已失效：政策版本或审批权限已变化，请先执行“重新引用最新版本”再提交")
	case "submitted":
		return nil, conflict("草稿已提交为申请 %s，请勿重复提交", d.ApplicationID)
	}
	if err := validatePolicyReference(d.Ref); err != nil {
		return nil, err
	}

	app := &Application{
		ID:              s.nextID("APP"),
		DraftID:         d.ID,
		Title:           d.Title,
		Applicant:       d.Applicant,
		Department:      d.Department,
		Topic:           d.Topic,
		Reason:          d.Reason,
		Scope:           d.Scope,
		PolicyReference: d.Ref,
		ValidityDays:    d.ValidityDays,
		Status:          "submitted",
		SubmittedAt:     nowRFC(),
		History:         []HistoryEvent{},
	}
	submitActor := firstNonEmpty(actor, d.Applicant)
	appendHistory(&app.History, s, "submitted", fmt.Sprintf(
		"提交例外申请，引用制度 %s %s 与生效期 %s ~ %s；审批有效期 %d 天；审批权限「%s」",
		app.PolicyReference.PolicyCode, app.PolicyReference.PolicyVersion,
		app.PolicyReference.EffectiveFrom, app.PolicyReference.EffectiveTo,
		app.ValidityDays, app.PolicyReference.AuthorityName), submitActor)

	d.Status = "submitted"
	d.ApplicationID = app.ID
	d.UpdatedAt = nowRFC()
	appendHistory(&d.History, s, "submitted", "草稿已提交为申请 "+app.ID, submitActor)

	s.state.Applications = append(s.state.Applications, app)
	s.addAuditLocked("application.submitted", "例外申请 "+app.ID+" 已提交（引用 "+app.PolicyReference.PolicyVersion+"）", map[string]any{
		"applicationId": app.ID, "draftId": d.ID,
		"policyVersion": app.PolicyReference.PolicyVersion,
		"effectiveFrom": app.PolicyReference.EffectiveFrom,
		"effectiveTo":   app.PolicyReference.EffectiveTo,
	})
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return cloneJSON(app), nil
}

// GetDraft 返回单个草稿的深拷贝。
func (s *Store) GetDraft(id string) (*Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.findDraftLocked(id)
	if d == nil {
		return nil, notFound("草稿不存在：%s", id)
	}
	return cloneJSON(d), nil
}
