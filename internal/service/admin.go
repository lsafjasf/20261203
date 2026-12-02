package service

import (
	"strings"
	"time"

	"prapproval/internal/domain"
	"prapproval/internal/mock"
	"prapproval/internal/store"
)

// AdjustBudgetVersion 调整某个预算版本的总额；影响该预算家族下所有未终态申请。
func (s *Service) AdjustBudgetVersion(versionID string, in AdjustBudgetInput) (*BudgetChangeResult, error) {
	versionID = strings.TrimSpace(versionID)
	if in.TotalCents <= 0 {
		return nil, validationError("预算总额必须大于 0（单位：分）")
	}
	result := &BudgetChangeResult{BudgetVersionID: versionID, ChangeKind: "adjust_total"}
	err := s.store.Update(func(d *store.Data) error {
		now := s.now()
		bv := findBudgetVersion(d, versionID)
		if bv == nil {
			return notFoundError("budget_not_found", "预算版本 %s 不存在", versionID)
		}
		oldTotal := bv.TotalCents
		bv.TotalCents = domain.Cents(in.TotalCents)
		if strings.TrimSpace(in.Note) != "" {
			bv.Note = truncate(strings.TrimSpace(in.Note), 120)
		}
		addEvent(d, now, "budget.changed", "",
			"预算版本 "+bv.ID+" 总额由 "+formatYuan(oldTotal)+" 元调整为 "+formatYuan(bv.TotalCents)+" 元")

		reason := "预算版本 " + bv.ID + " 总额调整（" + formatYuan(oldTotal) + " → " + formatYuan(bv.TotalCents) + " 元），未完成路径失效重算"
		affected := pendingRequisitionsOfBudget(d, bv.BudgetID)
		for _, req := range affected {
			result.Affected = append(result.Affected, req.ID)
			if s.recomputePath(d, now, req, reason, true) {
				result.Recomputed = append(result.Recomputed, req.ID)
			} else {
				result.Blocked = append(result.Blocked, req.ID)
			}
		}
		return nil
	})
	return result, err
}

// PublishBudgetVersion 为预算家族发布新版本并把旧版本置为非当前。
func (s *Service) PublishBudgetVersion(in PublishBudgetInput) (*BudgetChangeResult, error) {
	in.BudgetID = strings.TrimSpace(in.BudgetID)
	if in.BudgetID == "" {
		return nil, validationError("请选择预算家族")
	}
	if in.TotalCents <= 0 {
		return nil, validationError("新版本预算总额必须大于 0（单位：分）")
	}
	result := &BudgetChangeResult{ChangeKind: "publish_version"}
	err := s.store.Update(func(d *store.Data) error {
		now := s.now()
		family := activeBudgetVersion(d, in.BudgetID)
		if family == nil {
			return notFoundError("budget_not_found", "预算家族 %s 不存在", in.BudgetID)
		}
		nextVersion := family.Version + 1
		newID := in.BudgetID + "-v" + itoaNum(nextVersion)
		if findBudgetVersion(d, newID) != nil {
			return conflictError("budget_version_exists", "预算版本 %s 已存在", newID)
		}
		for i := range d.BudgetVersions {
			if d.BudgetVersions[i].BudgetID == in.BudgetID {
				d.BudgetVersions[i].Active = false
			}
		}
		bv := domain.BudgetVersion{
			ID: newID, BudgetID: in.BudgetID, Name: family.Name, Period: family.Period,
			Version: nextVersion, TotalCents: domain.Cents(in.TotalCents), Currency: family.Currency,
			Active: true, Note: truncate(strings.TrimSpace(in.Note), 120),
			CreatedAt: now.UTC().Format(time.RFC3339),
		}
		d.BudgetVersions = append(d.BudgetVersions, bv)
		result.BudgetVersionID = newID
		addEvent(d, now, "budget.changed", "",
			"预算家族 "+in.BudgetID+" 发布新版本 "+newID+"，总额 "+formatYuan(bv.TotalCents)+" 元，旧版本停用")

		reason := "预算发布新版本 " + newID + "（总额 " + formatYuan(bv.TotalCents) + " 元），未完成路径失效重算并切换预算版本"
		for _, req := range pendingRequisitionsOfBudget(d, in.BudgetID) {
			result.Affected = append(result.Affected, req.ID)
			if s.recomputePath(d, now, req, reason, true) {
				result.Recomputed = append(result.Recomputed, req.ID)
			} else {
				result.Blocked = append(result.Blocked, req.ID)
			}
		}
		return nil
	})
	return result, err
}

// AssignApprover 变更某审批角色的现任审批人，触发含该角色的未完成路径重算。
func (s *Service) AssignApprover(role string, in AssignApproverInput) (*ApproverChangeResult, error) {
	role = strings.TrimSpace(role)
	in.ApproverID = strings.TrimSpace(in.ApproverID)
	if role == "" || in.ApproverID == "" {
		return nil, validationError("角色与审批人不能为空")
	}
	result := &ApproverChangeResult{Role: role, ApproverID: in.ApproverID}
	err := s.store.Update(func(d *store.Data) error {
		var roleLabelText string
		roleFound := false
		for _, r := range d.Roster.Roles {
			if r.Role == role {
				roleFound = true
				roleLabelText = r.Label
			}
		}
		if !roleFound {
			return notFoundError("role_not_found", "审批角色 %q 不存在", role)
		}
		person := personByID(d, in.ApproverID)
		if person == nil || person.Kind != "approver" {
			return validationError("审批人 %q 不存在或不是审批人员", in.ApproverID)
		}
		oldApproverID := d.Roster.Assignments[role]
		d.Roster.Assignments[role] = person.ID
		result.ApproverName = person.Name
		now := s.now()
		addEvent(d, now, "approver.changed", "",
			"审批角色「"+roleLabelText+"」审批人由 "+approverNameByID(d, oldApproverID)+" 变更为 "+person.Name)

		reason := "审批人变更：角色「" + roleLabelText + "」现由 " + person.Name +
			" 担任，未完成路径失效重算；已办意见保留不改写"
		for _, req := range pendingRequisitionsContainingRole(d, role) {
			result.Affected = append(result.Affected, req.ID)
			if s.recomputePath(d, now, req, reason, false) {
				result.Recomputed = append(result.Recomputed, req.ID)
			} else {
				result.Blocked = append(result.Blocked, req.ID)
			}
		}
		return nil
	})
	return result, err
}

// recomputePath 把当前活跃路径轮次标记失效，按最新 mock 规则与名册重算一轮。
// renewReservation 为 true 时释放旧预留并按当前预算版本重新预留。
// 返回 true 表示新轮次已生成且申请保持可审批状态。
func (s *Service) recomputePath(d *store.Data, now time.Time, req *domain.Requisition, reason string, renewReservation bool) bool {
	ts := now.UTC().Format(time.RFC3339)
	old := activePath(req)
	if old != nil {
		old.Status = domain.PathInvalidated
		old.InvalidatedAt = ts
		old.InvalidateReason = reason
	}
	if renewReservation {
		releaseHeldReservations(d, req.ID, ts, "路径失效重算：释放旧预算预留")
	}

	bv := activeBudgetVersion(d, req.BudgetID)
	if bv == nil {
		req.Status = domain.StatusBlocked
		req.StatusReason = "预算家族 " + req.BudgetID + " 没有可用版本，无法重算路径"
		req.UpdatedAt = ts
		addEvent(d, now, "path.recompute_blocked", req.ID, req.StatusReason)
		return false
	}

	categories := make([]string, 0, len(req.Snapshot.Items))
	for _, item := range req.Snapshot.Items {
		categories = append(categories, item.Category)
	}
	pathInput := mock.PathInput{
		TotalCents: req.Snapshot.TotalCents, Categories: categories,
		HighRisk: hasHighRisk(req.RiskFlags),
	}
	candidates := mock.PlanPath(pathInput, d.Roster.Roles)
	chosen := pickCandidate(candidates, req.CandidateID)
	steps, err := resolveSteps(d, chosen.Steps)
	if err != nil {
		req.Status = domain.StatusBlocked
		req.StatusReason = err.Error()
		req.UpdatedAt = ts
		addEvent(d, now, "path.recompute_blocked", req.ID, "路径重算失败："+err.Error())
		return false
	}

	newRevisionNum := req.ActiveRevision + 1
	if renewReservation {
		occupied := occupiedForVersion(d, bv.ID)
		if req.Snapshot.TotalCents > bv.TotalCents-occupied {
			req.Status = domain.StatusBlocked
			req.StatusReason = "预算变更后额度不足：申请需 " + formatYuan(req.Snapshot.TotalCents) +
				" 元，版本 " + bv.ID + " 可用 " + formatYuan(bv.TotalCents-occupied) + " 元"
			req.UpdatedAt = ts
			req.Paths = append(req.Paths, newRevision(newRevisionNum, chosen, bv.ID, ts, steps))
			req.ActiveRevision = newRevisionNum
			req.BudgetVersionID = bv.ID
			addEvent(d, now, "path.recompute_blocked", req.ID, req.StatusReason)
			return false
		}
		reservationID := d.NextID("RSV", now)
		d.Reservations = append(d.Reservations, domain.Reservation{
			ID: reservationID, RequisitionID: req.ID, BudgetVersionID: bv.ID,
			AmountCents: req.Snapshot.TotalCents, Status: domain.ReservationHeld,
			Reason: "预算/路径变更重算后重新预留", CreatedAt: ts, UpdatedAt: ts,
		})
	}

	req.Paths = append(req.Paths, newRevision(newRevisionNum, chosen, bv.ID, ts, steps))
	req.ActiveRevision = newRevisionNum
	req.BudgetVersionID = bv.ID
	req.CandidateID = chosen.ID
	if req.Status == domain.StatusBlocked {
		req.Status = domain.StatusPending
		req.StatusReason = ""
	}
	req.UpdatedAt = ts
	addEvent(d, now, "path.recomputed", req.ID,
		"路径第 "+itoaNum(newRevisionNum)+" 轮已按最新规则重算（"+chosen.Name+
			"），旧轮次意见保留为历史记录；新轮次需重新审批")
	return true
}

func newRevision(num int, c *mock.Candidate, budgetVersionID, ts string, steps []domain.PathStep) domain.PathRevision {
	return domain.PathRevision{
		Revision: num, CandidateID: c.ID, CandidateName: c.Name,
		MatchReasons:    append([]string{}, c.MatchReasons...),
		BudgetVersionID: budgetVersionID, Status: domain.PathActive,
		CreatedAt: ts, Steps: steps,
	}
}

func pickCandidate(candidates []mock.Candidate, preferredID string) *mock.Candidate {
	for i := range candidates {
		if candidates[i].ID == preferredID && candidates[i].Eligible {
			return &candidates[i]
		}
	}
	for i := range candidates {
		if candidates[i].Recommended && candidates[i].Eligible {
			return &candidates[i]
		}
	}
	for i := range candidates {
		if candidates[i].Eligible {
			return &candidates[i]
		}
	}
	return &candidates[0]
}

func pendingRequisitionsOfBudget(d *store.Data, budgetID string) []*domain.Requisition {
	var out []*domain.Requisition
	for _, req := range d.Requisitions {
		if req.BudgetID == budgetID && (req.Status == domain.StatusPending || req.Status == domain.StatusBlocked) {
			out = append(out, req)
		}
	}
	return out
}

func pendingRequisitionsContainingRole(d *store.Data, role string) []*domain.Requisition {
	var out []*domain.Requisition
	for _, req := range d.Requisitions {
		if req.Status != domain.StatusPending && req.Status != domain.StatusBlocked {
			continue
		}
		rev := activePath(req)
		if rev == nil {
			continue
		}
		for _, step := range rev.Steps {
			if step.Role == role {
				out = append(out, req)
				break
			}
		}
	}
	return out
}

func hasHighRisk(flags []domain.RiskFlag) bool {
	for _, f := range flags {
		if f.Level == domain.RiskHigh || f.Level == domain.RiskMedium {
			return true
		}
	}
	return false
}

func approverNameByID(d *store.Data, id string) string {
	if p := personByID(d, id); p != nil {
		return p.Name
	}
	if id == "" {
		return "（未配置）"
	}
	return id
}
