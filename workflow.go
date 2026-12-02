package main

import (
	"fmt"
	"strings"
	"time"
)

type WorkflowRunResult struct {
	Incident  *Incident `json:"incident"`
	Processed []string  `json:"processed"`
	Retried   []string  `json:"retried"`
	Skipped   []string  `json:"skipped"`
}

func (s *Service) ExecuteWorkflow(id string, request WorkflowRequest, retryOnly bool) (*WorkflowRunResult, error) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	incident := s.findIncident(id)
	if incident == nil {
		return nil, newAPIError(404, "incident_not_found", "事故不存在")
	}
	scheduled := make(map[string]bool, len(request.SimulateFailure))
	for _, key := range request.SimulateFailure {
		scheduled[strings.TrimSpace(key)] = true
	}
	result := &WorkflowRunResult{
		Processed: []string{},
		Retried:   []string{},
		Skipped:   []string{},
	}
	now := s.now()
	incident.Workflow.LastRunAt = &now
	if retryOnly {
		incident.Workflow.LastAction = "retry_failed"
	} else {
		incident.Workflow.LastAction = "execute"
	}
	for index := range incident.Workflow.Steps {
		step := &incident.Workflow.Steps[index]
		if step.Status == StepStatusSucceeded {
			result.Skipped = append(result.Skipped, step.Key)
			continue
		}
		if retryOnly && step.Status != StepStatusFailed {
			result.Skipped = append(result.Skipped, step.Key)
			continue
		}
		if retryOnly {
			result.Retried = append(result.Retried, step.Key)
		} else {
			result.Processed = append(result.Processed, step.Key)
		}
		if existing := s.findExternalReceipt(step.IdempotencyKey); existing != nil {
			receipt := *existing
			step.Status = StepStatusSucceeded
			step.Receipt = &receipt
			step.LastError = ""
			step.UpdatedAt = now
			result.Skipped = append(result.Skipped, step.Key)
			if err := s.store.saveLocked(); err != nil {
				return nil, newAPIError(500, "persist_failed", err.Error())
			}
			continue
		}
		step.Attempts++
		step.UpdatedAt = now
		if scheduled[step.Key] {
			step.Status = StepStatusFailed
			step.LastError = "本地 mock 模拟外部服务暂时不可用"
			if err := s.store.saveLocked(); err != nil {
				return nil, newAPIError(500, "persist_failed", err.Error())
			}
			continue
		}
		receipt, err := s.invokeExternalMock(incident, *step, now)
		if err != nil {
			step.Status = StepStatusFailed
			step.LastError = err.Error()
			if saveErr := s.store.saveLocked(); saveErr != nil {
				return nil, newAPIError(500, "persist_failed", saveErr.Error())
			}
			continue
		}
		step.Status = StepStatusSucceeded
		step.LastError = ""
		step.Receipt = receipt
		s.store.state.ExternalActions = append(s.store.state.ExternalActions, *receipt)
		if err := s.store.saveLocked(); err != nil {
			return nil, newAPIError(500, "persist_failed", err.Error())
		}
	}
	incident.Workflow.Status = workflowStatus(incident.Workflow.Steps)
	incident.UpdatedAt = now
	if err := s.store.saveLocked(); err != nil {
		return nil, newAPIError(500, "persist_failed", err.Error())
	}
	result.Incident = cloneIncident(incident)
	return result, nil
}

func (s *Service) findExternalReceipt(idempotencyKey string) *ExternalReceipt {
	for index := range s.store.state.ExternalActions {
		if s.store.state.ExternalActions[index].IdempotencyKey == idempotencyKey {
			receipt := s.store.state.ExternalActions[index]
			return &receipt
		}
	}
	return nil
}

func (s *Service) invokeExternalMock(incident *Incident, step WorkflowStep, now time.Time) (*ExternalReceipt, error) {
	switch step.Key {
	case "notify_oncall":
		template := notificationTemplateFor(incident.Severity)
		reference := incident.ID
		if len(reference) > 8 {
			reference = reference[len(reference)-8:]
		}
		return &ExternalReceipt{
			ID:             newID("notification"),
			IdempotencyKey: step.IdempotencyKey,
			Kind:           "notification",
			Reference:      "MSG-" + strings.ToUpper(reference),
			Message:        fmt.Sprintf("%s | %s", template.Subject, strings.ReplaceAll(template.Body, "{{incident}}", incident.Title)),
			CreatedAt:      now,
		}, nil
	case "create_ticket":
		return &ExternalReceipt{
			ID:             newID("ticket"),
			IdempotencyKey: step.IdempotencyKey,
			Kind:           "ticket",
			Reference:      "TICKET-" + strings.ToUpper(incident.ID[len(incident.ID)-8:]),
			Message:        fmt.Sprintf("已创建 %s 事故工单：%s", incident.Severity, incident.Title),
			CreatedAt:      now,
		}, nil
	default:
		return nil, fmt.Errorf("未知外部步骤 %q", step.Key)
	}
}

func (s *Service) ExternalActions() []ExternalReceipt {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	receipts := make([]ExternalReceipt, len(s.store.state.ExternalActions))
	copy(receipts, s.store.state.ExternalActions)
	return receipts
}

func workflowStatus(steps []WorkflowStep) WorkflowStatus {
	if len(steps) == 0 {
		return WorkflowStatusNotStarted
	}
	hasFailed := false
	hasPending := false
	for _, step := range steps {
		switch step.Status {
		case StepStatusFailed:
			hasFailed = true
		case StepStatusPending:
			hasPending = true
		}
	}
	if hasFailed {
		return WorkflowStatusPartial
	}
	if hasPending {
		return WorkflowStatusRunning
	}
	return WorkflowStatusCompleted
}
