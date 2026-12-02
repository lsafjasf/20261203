package main

import (
	"errors"
	"fmt"
	"strings"
)

func (s *Service) Submit(id string, request SubmitRequest) (*SubmitResult, error) {
	actor := normalizeActor(request.Actor)
	s.mu.Lock()
	defer s.mu.Unlock()
	draft, err := s.store.LoadDraft(id)
	if err != nil {
		return nil, err
	}
	if request.IdempotencyKey == "" {
		request.IdempotencyKey = "auto-" + idempotentID(draft.ID, actor, fmt.Sprintf("%d", draft.Revision))
	}
	request.IdempotencyKey = strings.TrimSpace(request.IdempotencyKey)
	if len(request.IdempotencyKey) > 200 || len(request.IdempotencyKey) < 1 {
		return nil, badInput("幂等键无效")
	}
	if approvalExists(draft.Approval) {
		if draft.Approval.IdempotencyKey != request.IdempotencyKey {
			return nil, conflictError("approval_exists", "该申请已创建审批，不能重复提交")
		}
		return &SubmitResult{
			Status:         draft.Approval.Status,
			Approval:       draft.Approval,
			Validation:     []ValidationIssue{},
			Replayed:       true,
			Recoverable:    false,
			IdempotencyKey: request.IdempotencyKey,
			Message:        "已复用此前的审批，未重复创建",
		}, nil
	}
	if draft.Approval.Status == StatusSubmitting && draft.Approval.IdempotencyKey != request.IdempotencyKey {
		return nil, conflictError("submission_in_progress", "另一把幂等键的提交正在进行，不能并行创建审批")
	}
	if draft.Approval.Status == StatusFailed && draft.Approval.IdempotencyKey != request.IdempotencyKey {
		request.IdempotencyKey = draft.Approval.IdempotencyKey
	}
	issues := validateSubmission(draft, s.schema)
	if len(issues) > 0 {
		result := &SubmitResult{
			Status:         StatusNeedsAttention,
			Approval:       draft.Approval,
			Validation:     issues,
			Recoverable:    true,
			IdempotencyKey: request.IdempotencyKey,
			Message:        "请先补全并确认资料",
		}
		return nil, &AppError{
			Status:  422,
			Code:    "validation_failed",
			Message: result.Message,
			Details: result,
		}
	}
	at := nowUTC()
	approvalID := "approval-" + idempotentID(draft.ID, request.IdempotencyKey)
	existingRecord, err := s.store.LoadApproval(approvalID)
	if err != nil {
		return nil, err
	}
	if request.SimulateFailure && existingRecord == nil {
		draft.Approval.Status = StatusFailed
		draft.Approval.IdempotencyKey = request.IdempotencyKey
		draft.Approval.Failure = "审批服务暂不可用（本地模拟故障）"
		draft.Approval.Attempts = append(draft.Approval.Attempts, SubmissionAttempt{
			At:             at,
			Actor:          actor,
			IdempotencyKey: request.IdempotencyKey,
			Outcome:        "failed",
			Message:        draft.Approval.Failure,
		})
		draft.Revision++
		draft.UpdatedAt = at
		if err := s.store.SaveDraft(draft); err != nil {
			return nil, err
		}
		if err := s.saveSnapshot(draft, actor, "submit_failed", nil); err != nil {
			return nil, err
		}
		result := &SubmitResult{
			Status:         StatusFailed,
			Approval:       draft.Approval,
			Validation:     []ValidationIssue{},
			Recoverable:    true,
			IdempotencyKey: request.IdempotencyKey,
			Message:        "提交失败，可保留当前页面并重试；审批尚未创建",
		}
		return nil, &AppError{
			Status:  503,
			Code:    "submission_failed",
			Message: result.Message,
			Details: result,
		}
	}
	if draft.Approval.Status != StatusSubmitting {
		draft.Approval.Status = StatusSubmitting
		draft.Approval.IdempotencyKey = request.IdempotencyKey
		draft.Approval.Failure = ""
		draft.Approval.Attempts = append(draft.Approval.Attempts, SubmissionAttempt{
			At:             at,
			Actor:          actor,
			IdempotencyKey: request.IdempotencyKey,
			Outcome:        "started",
		})
		draft.Revision++
		draft.UpdatedAt = at
		if err := s.store.SaveDraft(draft); err != nil {
			return nil, err
		}
		if err := s.saveSnapshot(draft, actor, "submit_started", nil); err != nil {
			return nil, err
		}
	}
	record := existingRecord
	if record == nil {
		record = &ApprovalRecord{
			ApprovalID:   approvalID,
			DraftID:      draft.ID,
			DraftVersion: draft.Revision,
			Status:       StatusPending,
			CreatedAt:    at,
			Actor:        actor,
			Snapshot:     draft.Revision + 1,
		}
		if err := s.store.CreateApproval(record); err != nil && !errors.Is(err, ErrApprovalExists) {
			return nil, s.failRecoverable(draft, actor, request.IdempotencyKey, "审批记录写入失败", err)
		}
		if errors.Is(err, ErrApprovalExists) {
			record, err = s.store.LoadApproval(approvalID)
			if err != nil || record == nil {
				return nil, s.failRecoverable(draft, actor, request.IdempotencyKey, "审批记录读取失败", err)
			}
		}
	}
	submittedAt := at
	createdAt := record.CreatedAt
	draft.Approval.Status = StatusPending
	draft.Approval.ApprovalID = approvalID
	draft.Approval.IdempotencyKey = request.IdempotencyKey
	draft.Approval.Failure = ""
	draft.Approval.SubmittedAt = &submittedAt
	draft.Approval.CreatedAt = &createdAt
	draft.Approval.Attempts = append(draft.Approval.Attempts, SubmissionAttempt{
		At:             at,
		Actor:          actor,
		IdempotencyKey: request.IdempotencyKey,
		Outcome:        "created",
		Message:        "审批已创建",
	})
	draft.Revision++
	draft.UpdatedAt = at
	if err := s.store.SaveDraft(draft); err != nil {
		return nil, err
	}
	if err := s.saveSnapshot(draft, actor, "submitted", nil); err != nil {
		return nil, err
	}
	return &SubmitResult{
		Status:         StatusPending,
		Approval:       draft.Approval,
		Validation:     []ValidationIssue{},
		Replayed:       existingRecord != nil,
		Recoverable:    false,
		IdempotencyKey: request.IdempotencyKey,
		Message:        "审批已创建",
	}, nil
}

func approvalExists(approval ApprovalState) bool {
	switch approval.Status {
	case StatusPending, StatusApproved, StatusRejected:
		return approval.ApprovalID != ""
	default:
		return false
	}
}

func approvalCreationLocked(status string) bool {
	switch status {
	case StatusSubmitting, StatusPending, StatusApproved, StatusRejected:
		return true
	default:
		return false
	}
}

func validateSubmission(draft *Draft, schema *SchemaIndex) []ValidationIssue {
	issues := make([]ValidationIssue, 0, 8)
	for _, field := range schema.Schema.Fields {
		state := draft.Fields[field.Key]
		if requiredEmpty(field, state) {
			issues = append(issues, ValidationIssue{
				FieldKey: field.Key,
				Label:    field.Label,
				Code:     "required",
				Message:  field.Label + " 尚未填写",
			})
		}
		if state == nil || !state.Confirmed {
			issues = append(issues, ValidationIssue{
				FieldKey: field.Key,
				Label:    field.Label,
				Code:     "unconfirmed",
				Message:  field.Label + " 尚未确认",
			})
		}
	}
	return issues
}

func (s *Service) failRecoverable(draft *Draft, actor, idempotencyKey, message string, cause error) error {
	at := nowUTC()
	draft.Approval.Status = StatusFailed
	draft.Approval.Failure = message
	draft.Approval.IdempotencyKey = idempotencyKey
	draft.Approval.Attempts = append(draft.Approval.Attempts, SubmissionAttempt{
		At:             at,
		Actor:          actor,
		IdempotencyKey: idempotencyKey,
		Outcome:        "failed",
		Message:        message,
	})
	draft.Revision++
	draft.UpdatedAt = at
	if err := s.store.SaveDraft(draft); err != nil {
		return err
	}
	if err := s.saveSnapshot(draft, actor, "submit_failed", nil); err != nil {
		return err
	}
	if cause != nil {
		return fmt.Errorf("%s: %w", message, cause)
	}
	return errors.New(message)
}

func (s *Service) Decide(id, decision, note, actor string) (*ApprovalState, error) {
	decision = strings.ToLower(strings.TrimSpace(decision))
	if decision != "approve" && decision != "reject" {
		return nil, badInput("审批决定必须为 approve 或 reject")
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 300 {
		return nil, badInput("审批备注过长")
	}
	actor = normalizeActor(actor)
	s.mu.Lock()
	defer s.mu.Unlock()
	draft, err := s.store.LoadDraft(id)
	if err != nil {
		return nil, err
	}
	if draft.Approval.Status != StatusPending || draft.Approval.ApprovalID == "" {
		return nil, conflictError("approval_not_pending", "当前审批不在待审批状态")
	}
	status := StatusApproved
	if decision == "reject" {
		status = StatusRejected
	}
	at := nowUTC()
	record, err := s.store.LoadApproval(draft.Approval.ApprovalID)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, conflictError("approval_missing", "审批记录不存在")
	}
	record.Status = status
	if err := s.store.SaveApproval(record); err != nil {
		return nil, err
	}
	draft.Approval.Status = status
	draft.Approval.DecidedAt = &at
	draft.Approval.DecisionNote = note
	draft.Approval.Attempts = append(draft.Approval.Attempts, SubmissionAttempt{
		At:      at,
		Actor:   actor,
		Outcome: status,
		Message: note,
	})
	draft.Revision++
	draft.UpdatedAt = at
	if err := s.store.SaveDraft(draft); err != nil {
		return nil, err
	}
	if err := s.saveSnapshot(draft, actor, "approval_"+status, nil); err != nil {
		return nil, err
	}
	return &draft.Approval, nil
}

func (s *Service) Approval(id string) (*ApprovalState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	draft, err := s.store.LoadDraft(id)
	if err != nil {
		return nil, err
	}
	return &draft.Approval, nil
}
