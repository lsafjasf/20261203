package main

import (
	"fmt"
	"strings"
)

// DecisionInput 是审批 / 复审裁决请求体。
type DecisionInput struct {
	Approver string `json:"approver"`
	Decision string `json:"decision"` // approve | reject
	Comment  string `json:"comment"`
}

func validateDecision(in DecisionInput) (string, string, error) {
	approver := strings.TrimSpace(in.Approver)
	decision := strings.TrimSpace(strings.ToLower(in.Decision))
	if approver == "" {
		return "", "", badRequest("请填写审批人姓名")
	}
	if decision != "approve" && decision != "reject" {
		return "", "", badRequest("decision 必须为 approve 或 reject")
	}
	return approver, decision, nil
}

// DecideApplication 处理申请审批：通过则生成带审批有效期的生效例外；驳回则申请终止。
func (s *Store) DecideApplication(id string, in DecisionInput) (*Application, *Exception, error) {
	approver, decision, err := validateDecision(in)
	if err != nil {
		return nil, nil, err
	}
	comment := strings.TrimSpace(in.Comment)

	s.mu.Lock()
	defer s.mu.Unlock()
	app := s.findApplicationLocked(id)
	if app == nil {
		return nil, nil, notFound("申请不存在：%s", id)
	}
	if app.Status != "submitted" {
		return nil, nil, conflict("申请 %s 当前状态为 %s，不能重复审批", id, app.Status)
	}
	if err := validatePolicyReference(app.PolicyReference); err != nil {
		return nil, nil, err
	}

	app.Approver = approver
	app.DecisionComment = comment
	app.DecisionAt = nowRFC()

	if decision == "reject" {
		app.Status = "rejected"
		appendHistory(&app.History, s, "rejected", fmt.Sprintf("审批驳回：%s", comment), approver)
		s.addAuditLocked("application.rejected", "申请 "+app.ID+" 被 "+approver+" 驳回", map[string]any{
			"applicationId": app.ID, "approver": approver,
		})
		if err := s.saveLocked(); err != nil {
			return nil, nil, err
		}
		return cloneJSON(app), nil, nil
	}

	today := todayDate()
	ex := &Exception{
		ID:              s.nextID("EX"),
		ApplicationID:   app.ID,
		DraftID:         app.DraftID,
		Title:           app.Title,
		Applicant:       app.Applicant,
		Department:      app.Department,
		Topic:           app.Topic,
		PolicyReference: app.PolicyReference,
		ValidityDays:    app.ValidityDays,
		ValidFrom:       today,
		ValidUntil:      dateAfterDays(app.ValidityDays),
		Status:          "active",
		ReviewIDs:       []string{},
		History:         []HistoryEvent{},
		CreatedAt:       nowRFC(),
		UpdatedAt:       nowRFC(),
	}
	appendHistory(&ex.History, s, "approved", fmt.Sprintf(
		"审批通过，例外生效：审批有效期 %s ~ %s（%d 天，依据 %s %s）。条件变化将触发复审，复审期间中止有效。",
		ex.ValidFrom, ex.ValidUntil, ex.ValidityDays,
		ex.PolicyReference.PolicyCode, ex.PolicyReference.PolicyVersion), approver)

	app.Status = "approved"
	app.ExceptionID = ex.ID
	appendHistory(&app.History, s, "approved", fmt.Sprintf("审批通过，生成例外 %s，有效期至 %s", ex.ID, ex.ValidUntil), approver)
	if d := s.findDraftLocked(app.DraftID); d != nil {
		appendHistory(&d.History, s, "approved", fmt.Sprintf("申请 %s 已批准，例外 %s 生效", app.ID, ex.ID), approver)
	}

	s.state.Exceptions = append(s.state.Exceptions, ex)
	s.addAuditLocked("exception.approved", "例外 "+ex.ID+" 批准生效，有效期至 "+ex.ValidUntil, map[string]any{
		"exceptionId": ex.ID, "applicationId": app.ID, "approver": approver,
		"validFrom": ex.ValidFrom, "validUntil": ex.ValidUntil,
		"policyVersion": ex.PolicyReference.PolicyVersion,
	})
	if err := s.saveLocked(); err != nil {
		return nil, nil, err
	}
	return cloneJSON(app), cloneJSON(ex), nil
}

// ResolveReview 裁决复审：通过则按当前制度/权限重新确认有效期并恢复有效；
// 驳回则例外撤销。复审期间例外状态为 re_review，不继续有效。
func (s *Store) ResolveReview(id string, in DecisionInput) (*ReviewCase, *Exception, error) {
	approver, decision, err := validateDecision(in)
	if err != nil {
		return nil, nil, err
	}
	comment := strings.TrimSpace(in.Comment)

	s.mu.Lock()
	defer s.mu.Unlock()
	rv := s.findReviewLocked(id)
	if rv == nil {
		return nil, nil, notFound("复审任务不存在：%s", id)
	}
	if rv.Status != "open" {
		return nil, nil, conflict("复审任务 %s 已裁决（%s）", id, rv.Status)
	}
	ex := s.findExceptionLocked(rv.ExceptionID)
	if ex == nil {
		return nil, nil, fmt.Errorf("复审 %s 关联的例外 %s 不存在", id, rv.ExceptionID)
	}

	rv.Approver = approver
	rv.Comment = comment
	rv.ResolvedAt = nowRFC()

	if decision == "reject" {
		rv.Status = "rejected"
		ex.Status = "revoked"
		ex.UpdatedAt = nowRFC()
		appendHistory(&ex.History, s, "review_rejected", fmt.Sprintf(
			"复审 %s（%s）未通过：%s；例外撤销，不再有效。", rv.ID, rv.ConditionName, comment), approver)
		s.addAuditLocked("review.rejected", "复审 "+rv.ID+" 驳回，例外 "+ex.ID+" 撤销", map[string]any{
			"reviewId": rv.ID, "exceptionId": ex.ID, "approver": approver,
		})
		if err := s.saveLocked(); err != nil {
			return nil, nil, err
		}
		return cloneJSON(rv), cloneJSON(ex), nil
	}

	ref, err := s.buildRefLocked()
	if err != nil {
		return nil, nil, err
	}
	rv.Status = "approved"
	rv.ReviewRef = &ref
	rv.NewValidUntil = dateAfterDays(ref.ExceptionValidityDays)

	ex.PolicyReference = ref
	ex.ValidityDays = ref.ExceptionValidityDays
	ex.ValidFrom = todayDate()
	ex.ValidUntil = rv.NewValidUntil
	ex.Status = "active"
	ex.LastReviewAt = nowRFC()
	ex.UpdatedAt = nowRFC()
	appendHistory(&ex.History, s, "review_approved", fmt.Sprintf(
		"复审 %s（%s）通过：按 %s %s（生效期 %s ~ %s）与审批权限「%s」重新确认，有效期重置为 %s ~ %s。",
		rv.ID, rv.ConditionName, ref.PolicyCode, ref.PolicyVersion,
		ref.EffectiveFrom, ref.EffectiveTo, ref.AuthorityName, ex.ValidFrom, ex.ValidUntil), approver)
	s.addAuditLocked("review.approved", "复审 "+rv.ID+" 通过，例外 "+ex.ID+" 恢复有效至 "+ex.ValidUntil, map[string]any{
		"reviewId": rv.ID, "exceptionId": ex.ID, "approver": approver,
		"newValidUntil": ex.ValidUntil, "policyVersion": ref.PolicyVersion,
	})
	if err := s.saveLocked(); err != nil {
		return nil, nil, err
	}
	return cloneJSON(rv), cloneJSON(ex), nil
}

// GetReview 返回单个复审任务深拷贝。
func (s *Store) GetReview(id string) (*ReviewCase, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rv := s.findReviewLocked(id)
	if rv == nil {
		return nil, notFound("复审任务不存在：%s", id)
	}
	return cloneJSON(rv), nil
}
