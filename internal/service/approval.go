package service

import (
	"strings"
	"time"

	"prapproval/internal/domain"
	"prapproval/internal/store"
)

// Approve 处理当前环节审批。状态机与意见唯一性保证：
// 重复审批、越权审批、跳步审批均不会生效，且意见只追加不可改写。
func (s *Service) Approve(reqID string, in ApprovalInput) (*Detail, error) {
	in.ApproverID = strings.TrimSpace(in.ApproverID)
	in.Decision = strings.TrimSpace(in.Decision)
	in.Comment = strings.TrimSpace(in.Comment)
	if in.ApproverID == "" {
		return nil, validationError("请选择当前审批人")
	}
	if in.Decision != domain.DecisionApprove && in.Decision != domain.DecisionReject {
		return nil, validationError("审批动作只能是 approve 或 reject")
	}
	if in.Decision == domain.DecisionReject && in.Comment == "" {
		return nil, validationError("驳回时必须填写审批意见")
	}

	err := s.store.Update(func(d *store.Data) error {
		now := s.now()
		ts := now.UTC().Format(time.RFC3339)
		req := findRequisition(d, reqID)
		if req == nil {
			return notFoundError("requisition_not_found", "采购申请 %s 不存在", reqID)
		}

		if req.Status != domain.StatusPending {
			return conflictError("duplicate_approval",
				"申请 %s 当前状态为 %s，审批不能重复生效", reqID, statusLabel(req.Status))
		}
		rev := activePath(req)
		if rev == nil || rev.Status != domain.PathActive {
			return conflictError("path_not_active", "申请 %s 的当前路径已失效，请等待重算", reqID)
		}

		currentIdx := -1
		for i := range rev.Steps {
			if rev.Steps[i].Status == domain.StepPending {
				currentIdx = i
				break
			}
		}
		if currentIdx == -1 {
			return conflictError("duplicate_approval", "申请 %s 的全部环节均已处理，重复审批不生效", reqID)
		}
		step := &rev.Steps[currentIdx]
		if in.ApproverID != step.ApproverID {
			return forbiddenError("not_current_approver",
				"当前环节为「%s」，应由 %s（%s）审批；%s 无权处理本环节",
				step.RoleLabel, step.ApproverName, step.ApproverID, in.ApproverID)
		}
		approver := personByID(d, in.ApproverID)
		if approver == nil || approver.Kind != "approver" {
			return validationError("审批人 %q 不存在", in.ApproverID)
		}

		// 双重保险：同一（申请, 轮次, 环节）只允许一条意见。
		for _, op := range d.Opinions {
			if op.RequisitionID == reqID && op.Revision == rev.Revision && op.Seq == step.Seq {
				return conflictError("duplicate_approval", "环节 %d 已存在审批意见，重复审批不生效", step.Seq)
			}
		}

		opID := d.NextID("OPN", now)
		opinion := domain.Opinion{
			ID: opID, RequisitionID: reqID, Revision: rev.Revision, Seq: step.Seq,
			Role: step.Role, ApproverID: approver.ID, ApproverName: approver.Name,
			Decision: in.Decision, Comment: in.Comment, CreatedAt: ts,
		}
		d.Opinions = append(d.Opinions, opinion)
		step.OpinionID = opID
		req.UpdatedAt = ts

		if in.Decision == domain.DecisionReject {
			step.Status = domain.StepRejected
			req.Status = domain.StatusRejected
			req.StatusReason = truncate(in.Comment, 200)
			releaseHeldReservations(d, reqID, ts, "审批驳回，释放预留额度")
			addEvent(d, now, "requisition.rejected", reqID,
				approver.Name+" 在第 "+itoaNum(rev.Revision)+" 轮第 "+itoaNum(step.Seq)+
					" 环节（"+step.RoleLabel+"）驳回："+truncate(in.Comment, 60))
		} else {
			step.Status = domain.StepApproved
			nextPending := false
			for i := currentIdx + 1; i < len(rev.Steps); i++ {
				if rev.Steps[i].Status == domain.StepPending {
					nextPending = true
					break
				}
			}
			if nextPending {
				addEvent(d, now, "step.approved", reqID,
					approver.Name+" 同意第 "+itoaNum(rev.Revision)+" 轮第 "+itoaNum(step.Seq)+
						" 环节（"+step.RoleLabel+"），进入下一审批环节")
			} else {
				req.Status = domain.StatusApproved
				req.StatusReason = ""
				commitHeldReservations(d, reqID, ts)
				addEvent(d, now, "requisition.approved", reqID,
					"全部审批环节通过，申请 "+reqID+" 生效，预留额度转为正式占用")
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetDetail(reqID)
}

// Withdraw 由申请人撤回待审批申请，必须释放全部 held 预留额度。
func (s *Service) Withdraw(reqID, applicantID string) (*Detail, error) {
	applicantID = strings.TrimSpace(applicantID)
	if applicantID == "" {
		return nil, validationError("请选择申请人")
	}
	err := s.store.Update(func(d *store.Data) error {
		now := s.now()
		ts := now.UTC().Format(time.RFC3339)
		req := findRequisition(d, reqID)
		if req == nil {
			return notFoundError("requisition_not_found", "采购申请 %s 不存在", reqID)
		}
		if req.ApplicantID != applicantID {
			return forbiddenError("not_applicant", "只有申请人 %s 可以撤回该申请", req.ApplicantName)
		}
		if req.Status == domain.StatusApproved || req.Status == domain.StatusRejected || req.Status == domain.StatusWithdrawn {
			return conflictError("withdraw_conflict", "申请已处于终态 %s，不能撤回", statusLabel(req.Status))
		}
		released := releaseHeldReservations(d, reqID, ts, "申请人撤回，释放预留额度")
		req.Status = domain.StatusWithdrawn
		req.StatusReason = "申请人主动撤回"
		req.UpdatedAt = ts
		addEvent(d, now, "requisition.withdrawn", reqID,
			req.ApplicantName+" 撤回申请 "+reqID+"，释放预留 "+itoaNum(released)+" 笔")
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetDetail(reqID)
}

// releaseHeldReservations 把申请单下所有 held 预留置为 released，返回笔数。
func releaseHeldReservations(d *store.Data, reqID, ts, reason string) int {
	count := 0
	for i := range d.Reservations {
		rs := &d.Reservations[i]
		if rs.RequisitionID == reqID && rs.Status == domain.ReservationHeld {
			rs.Status = domain.ReservationReleased
			rs.Reason = reason
			rs.UpdatedAt = ts
			rs.ReleasedAt = ts
			count++
		}
	}
	return count
}

// commitHeldReservations 审批通过后把 held 预留转为 committed。
func commitHeldReservations(d *store.Data, reqID, ts string) {
	for i := range d.Reservations {
		rs := &d.Reservations[i]
		if rs.RequisitionID == reqID && rs.Status == domain.ReservationHeld {
			rs.Status = domain.ReservationCommitted
			rs.Reason = "审批全部通过，预留转为正式占用"
			rs.UpdatedAt = ts
		}
	}
}

func statusLabel(status string) string {
	switch status {
	case domain.StatusPending:
		return "审批中"
	case domain.StatusApproved:
		return "已通过"
	case domain.StatusRejected:
		return "已驳回"
	case domain.StatusWithdrawn:
		return "已撤回"
	case domain.StatusBlocked:
		return "额度阻断"
	default:
		return status
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func itoaNum(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
