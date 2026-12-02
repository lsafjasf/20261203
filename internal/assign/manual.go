package assign

import (
	"fmt"

	"contractdispatch/internal/domain"
)

// ReassignInput 人工改派请求。
type ReassignInput struct {
	ContractID string
	ClauseID   string
	ToUserID   string
	Operator   string
	Note       string
}

// Reassign 人工改派：写入审计记录并锁定 manual 状态，
// 此后新解析与容量重算都不能覆盖该路径。
func (e *Engine) Reassign(in ReassignInput) (domain.Assignment, error) {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()

	unlock := e.store.LockContract(in.ContractID)
	defer unlock()

	reviewer, err := e.store.GetReviewer(in.ToUserID)
	if err != nil {
		return domain.Assignment{}, err
	}

	assignments, err := e.store.LoadAssignments()
	if err != nil {
		return domain.Assignment{}, err
	}

	idx := -1
	for i := range assignments {
		if assignments[i].ContractID == in.ContractID && assignments[i].ClauseID == in.ClauseID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return domain.Assignment{}, fmt.Errorf("assignment for clause %s not found", in.ClauseID)
	}

	from := assignments[idx].ReviewerID
	now := e.now()
	updated := assignments[idx]
	updated.ReviewerID = reviewer.ID
	updated.Status = domain.StatusManual
	updated.UpdatedAt = now
	updated.ReassignSeq++
	updated.Reason = fmt.Sprintf("人工改派：%s → %s；%s", from, reviewer.ID, in.Note)
	assignments[idx] = updated

	if err := e.store.SaveAssignments(assignments); err != nil {
		return domain.Assignment{}, err
	}
	record := domain.ReassignmentRecord{
		ID:         e.nextID("reassign"),
		ClauseID:   in.ClauseID,
		ContractID: in.ContractID,
		FromUserID: from,
		ToUserID:   reviewer.ID,
		Operator:   in.Operator,
		Note:       in.Note,
		CreatedAt:  now,
	}
	if err := e.store.AppendReassignment(record); err != nil {
		return domain.Assignment{}, err
	}

	reviewers, err := e.store.LoadReviewers()
	if err != nil {
		return domain.Assignment{}, err
	}
	if err := e.store.AppendSnapshot(e.buildSnapshot(reviewers, newLoadIndex(reviewers, assignments), "manual-reassign")); err != nil {
		return domain.Assignment{}, err
	}
	return updated, nil
}

// Confirm 确认自动分派路径；确认后容量变化不再重算该路径。
func (e *Engine) Confirm(contractID, clauseID string) (domain.Assignment, error) {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()

	unlock := e.store.LockContract(contractID)
	defer unlock()

	assignments, err := e.store.LoadAssignments()
	if err != nil {
		return domain.Assignment{}, err
	}
	for i := range assignments {
		if assignments[i].ContractID == contractID && assignments[i].ClauseID == clauseID {
			if assignments[i].Status == domain.StatusBlocked {
				return domain.Assignment{}, fmt.Errorf("blocked assignment cannot be confirmed")
			}
			assignments[i].Status = domain.StatusConfirmed
			assignments[i].UpdatedAt = e.now()
			found := assignments[i]
			if err := e.store.SaveAssignments(assignments); err != nil {
				return domain.Assignment{}, err
			}
			return found, nil
		}
	}
	return domain.Assignment{}, fmt.Errorf("assignment for clause %s not found", clauseID)
}

// OpinionInput 审阅意见提交请求。
type OpinionInput struct {
	ContractID string
	ClauseID   string
	ReviewerID string
	Content    string
}

// SubmitOpinion 提交审阅意见。意见独立持久化，重新解析不会删除或覆盖。
func (e *Engine) SubmitOpinion(in OpinionInput) (domain.ReviewOpinion, error) {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()

	unlock := e.store.LockContract(in.ContractID)
	defer unlock()

	contract, err := e.store.GetContract(in.ContractID)
	if err != nil {
		return domain.ReviewOpinion{}, err
	}
	revision := 0
	for _, clause := range contract.Clauses {
		if clause.ID == in.ClauseID {
			revision = clause.Revision
			break
		}
	}

	opinion := domain.ReviewOpinion{
		ID:         e.nextID("opinion"),
		ClauseID:   in.ClauseID,
		ContractID: in.ContractID,
		ReviewerID: in.ReviewerID,
		Content:    in.Content,
		Revision:   revision,
		CreatedAt:  e.now(),
	}
	if err := e.store.AppendOpinion(opinion); err != nil {
		return domain.ReviewOpinion{}, err
	}
	return opinion, nil
}

// UpdateCapacity 调整审阅人容量并触发未确认路径重算。
func (e *Engine) UpdateCapacity(reviewerID string, capacity int) (domain.Reviewer, error) {
	if capacity < 0 {
		return domain.Reviewer{}, fmt.Errorf("capacity must be non-negative")
	}
	e.stateMu.Lock()
	defer e.stateMu.Unlock()

	reviewers, err := e.store.LoadReviewers()
	if err != nil {
		return domain.Reviewer{}, err
	}
	found := false
	for i := range reviewers {
		if reviewers[i].ID == reviewerID {
			reviewers[i].Capacity = capacity
			found = true
			break
		}
	}
	if !found {
		return domain.Reviewer{}, fmt.Errorf("reviewer %s not found", reviewerID)
	}
	if err := e.store.SaveReviewers(reviewers); err != nil {
		return domain.Reviewer{}, err
	}
	updated, _ := e.store.GetReviewer(reviewerID)

	// 容量变化：只重算未确认路径（manual/confirmed 在引擎内自动保留）。
	if err := e.RecalcOnCapacityChange(); err != nil {
		return domain.Reviewer{}, err
	}
	return updated, nil
}
