package service

import (
	"strconv"
	"strings"
	"time"

	"prapproval/internal/domain"
	"prapproval/internal/mock"
	"prapproval/internal/store"
)

// Submit 校验预算、并发预留并校验审批路径候选，随后落盘申请单、
// 目录快照、风险标记与预留额度。
func (s *Service) Submit(in SubmitInput) (*domain.Requisition, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.ApplicantID = strings.TrimSpace(in.ApplicantID)
	in.BudgetVersionID = strings.TrimSpace(in.BudgetVersionID)
	in.CandidateID = strings.TrimSpace(in.CandidateID)
	if in.Title == "" {
		return nil, validationError("请填写申请标题")
	}
	if len(in.Title) > 120 {
		return nil, validationError("申请标题不能超过 120 字")
	}
	if in.ApplicantID == "" {
		return nil, validationError("请选择申请人")
	}
	if in.BudgetVersionID == "" {
		return nil, validationError("请选择预算版本")
	}
	if in.CandidateID == "" {
		return nil, validationError("请选择审批路径候选")
	}

	var created *domain.Requisition
	err := s.store.Update(func(d *store.Data) error {
		now := s.now()
		ts := now.UTC().Format(time.RFC3339)

		applicant := personByID(d, in.ApplicantID)
		if applicant == nil || applicant.Kind != "applicant" {
			return validationError("申请人 %q 不存在", in.ApplicantID)
		}
		budget := findBudgetVersion(d, in.BudgetVersionID)
		if budget == nil {
			return notFoundError("budget_not_found", "预算版本 %s 不存在", in.BudgetVersionID)
		}
		if !budget.Active {
			return conflictError("budget_version_inactive", "预算版本 %s 已失效，请选择当前版本", budget.ID)
		}

		catalogBySKU := catalogMap(d)
		lines, total, err := buildSnapshotLines(in.Items, catalogBySKU)
		if err != nil {
			return err
		}
		risks, topRisk := mock.EvaluateRisks(lines, catalogBySKU)
		categories := make([]string, 0, len(lines))
		for _, line := range lines {
			categories = append(categories, line.Category)
		}
		pathInput := mock.PathInput{TotalCents: total, Categories: categories, HighRisk: topRisk != domain.RiskLow}

		candidate, err := mock.FindCandidate(pathInput, d.Roster.Roles, in.CandidateID)
		if err != nil {
			return conflictError("invalid_path", "审批路径校验失败：%s", err.Error())
		}
		steps, err := resolveSteps(d, candidate.Steps)
		if err != nil {
			return err
		}

		// 预算校验与并发预留：本回调持有 Store 写锁，check-and-reserve 原子完成。
		occupied := occupiedForVersion(d, budget.ID)
		available := budget.TotalCents - occupied
		if total > available {
			return conflictError("budget_exceeded",
				"预算不足：申请金额 %s 元，预算版本 %s 可用 %s 元（总额 %s，已预留 %s）",
				formatYuan(total), budget.ID, formatYuan(available), formatYuan(budget.TotalCents), formatYuan(occupied))
		}

		reqID := d.NextID("REQ", now)
		snapshotID := d.NextID("SNP", now)
		reservationID := d.NextID("RSV", now)

		d.Reservations = append(d.Reservations, domain.Reservation{
			ID: reservationID, RequisitionID: reqID, BudgetVersionID: budget.ID,
			AmountCents: total, Status: domain.ReservationHeld,
			Reason: "提交申请时按目录快照金额预留", CreatedAt: ts, UpdatedAt: ts,
		})

		revision := domain.PathRevision{
			Revision: 1, CandidateID: candidate.ID, CandidateName: candidate.Name,
			MatchReasons:    append([]string{}, candidate.MatchReasons...),
			BudgetVersionID: budget.ID, Status: domain.PathActive, CreatedAt: ts,
			Steps: steps,
		}
		req := &domain.Requisition{
			ID: reqID, Title: in.Title, ApplicantID: applicant.ID, ApplicantName: applicant.Name,
			Department: applicant.Department, BudgetID: budget.BudgetID, BudgetVersionID: budget.ID,
			Snapshot:       domain.CatalogSnapshot{SnapshotID: snapshotID, TakenAt: ts, Items: lines, TotalCents: total},
			RiskFlags:      risks,
			CandidateID:    candidate.ID,
			Paths:          []domain.PathRevision{revision},
			ActiveRevision: 1,
			Status:         domain.StatusPending,
			CreatedAt:      ts, UpdatedAt: ts, SubmittedAt: ts,
		}
		d.Requisitions = append(d.Requisitions, req)
		addEvent(d, now, "requisition.submitted", reqID,
			"提交采购申请 "+reqID+"：金额 "+formatYuan(total)+" 元，路径 "+candidate.Name+
				"，预留 "+reservationID+" 占用预算版本 "+budget.ID)
		created = cloneValue(req)
		return nil
	})
	return created, err
}

func formatYuan(c domain.Cents) string {
	neg := c < 0
	if neg {
		c = -c
	}
	whole := strconv.FormatInt(int64(c/100), 10)
	frac := c % 100
	if frac < 0 {
		frac = -frac
	}
	prefix := ""
	if neg {
		prefix = "-"
	}
	return prefix + whole + "." + padTwo(int64(frac))
}

func padTwo(v int64) string {
	if v < 10 {
		return "0" + strconv.FormatInt(v, 10)
	}
	return strconv.FormatInt(v, 10)
}
