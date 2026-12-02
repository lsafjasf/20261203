package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	return e.Message
}

func newAPIError(status int, code, message string) *APIError {
	return &APIError{Status: status, Code: code, Message: message}
}

type TaskPatch struct {
	Owner      *string `json:"owner"`
	Evidence   *string `json:"evidence"`
	ManualNote *string `json:"manualNote"`
}

type CompleteTaskRequest struct {
	Owner        string `json:"owner"`
	Evidence     string `json:"evidence"`
	ConfirmToken string `json:"confirmToken"`
	ManualNote   string `json:"manualNote"`
}

type WorkflowRequest struct {
	SimulateFailure []string `json:"simulateFailure"`
}

type RecalcResult struct {
	Incident  *Incident `json:"incident"`
	Added     []string  `json:"added"`
	Removed   []string  `json:"removed"`
	Preserved []string  `json:"preserved"`
}

type Service struct {
	store *Store
	now   func() time.Time
}

func NewService(store *Store) *Service {
	return &Service{store: store, now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) ListIncidents() []*Incident {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	incidents := make([]*Incident, 0, len(s.store.state.Incidents))
	for _, incident := range s.store.state.Incidents {
		incidents = append(incidents, cloneIncident(incident))
	}
	sort.Slice(incidents, func(i, j int) bool {
		return incidents[i].UpdatedAt.After(incidents[j].UpdatedAt)
	})
	return incidents
}

func (s *Service) GetIncident(id string) (*Incident, error) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	incident := s.findIncident(id)
	if incident == nil {
		return nil, newAPIError(404, "incident_not_found", "事故不存在")
	}
	return cloneIncident(incident), nil
}

func (s *Service) CreateIncident(title string, severity Severity) (*Incident, error) {
	title = strings.TrimSpace(title)
	if title == "" || len([]rune(title)) > 120 {
		return nil, newAPIError(400, "invalid_title", "事故标题需为 1-120 个字符")
	}
	if !validSeverity(severity) {
		return nil, newAPIError(400, "invalid_severity", "等级必须是 SEV1、SEV2 或 SEV3")
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	now := s.now()
	incident := &Incident{
		ID:        newID("inc"),
		Title:     title,
		Severity:  severity,
		Phase:     PhaseDetected,
		Revision:  1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.recalculateTasks(incident, now)
	incident.Workflow = newWorkflow(incident.ID)
	s.store.state.Incidents = append(s.store.state.Incidents, incident)
	if err := s.store.saveLocked(); err != nil {
		s.store.state.Incidents = s.store.state.Incidents[:len(s.store.state.Incidents)-1]
		return nil, newAPIError(500, "persist_failed", err.Error())
	}
	return cloneIncident(incident), nil
}

func (s *Service) ChangeSeverity(id string, severity Severity) (*RecalcResult, error) {
	if !validSeverity(severity) {
		return nil, newAPIError(400, "invalid_severity", "等级必须是 SEV1、SEV2 或 SEV3")
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	incident := s.findIncident(id)
	if incident == nil {
		return nil, newAPIError(404, "incident_not_found", "事故不存在")
	}
	if incident.Severity == severity {
		return &RecalcResult{
			Incident:  cloneIncident(incident),
			Added:     []string{},
			Removed:   []string{},
			Preserved: activeTaskKeys(incident),
		}, nil
	}
	oldSeverity := incident.Severity
	incident.Severity = severity
	incident.Revision++
	now := s.now()
	incident.UpdatedAt = now
	added, removed, preserved := s.recalculateTasksWithReport(incident, now)
	if err := s.store.saveLocked(); err != nil {
		incident.Severity = oldSeverity
		incident.Revision--
		return nil, newAPIError(500, "persist_failed", err.Error())
	}
	return &RecalcResult{
		Incident:  cloneIncident(incident),
		Added:     added,
		Removed:   removed,
		Preserved: preserved,
	}, nil
}

func (s *Service) ChangePhase(id string, phase Phase) (*Incident, error) {
	if !validPhase(phase) {
		return nil, newAPIError(400, "invalid_phase", "未知响应阶段")
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	incident := s.findIncident(id)
	if incident == nil {
		return nil, newAPIError(404, "incident_not_found", "事故不存在")
	}
	if err := validateTransition(incident.Phase, phase); err != nil {
		return nil, newAPIError(409, "invalid_phase_transition", err.Error())
	}
	if incident.Phase == phase {
		return cloneIncident(incident), nil
	}
	incident.Phase = phase
	incident.Revision++
	incident.UpdatedAt = s.now()
	if err := s.store.saveLocked(); err != nil {
		return nil, newAPIError(500, "persist_failed", err.Error())
	}
	return cloneIncident(incident), nil
}

func (s *Service) UpdateTask(incidentID, taskID string, patch TaskPatch) (*Incident, error) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	incident := s.findIncident(incidentID)
	if incident == nil {
		return nil, newAPIError(404, "incident_not_found", "事故不存在")
	}
	task := findTask(incident, taskID)
	if task == nil {
		return nil, newAPIError(404, "task_not_found", "任务不存在")
	}
	if task.Status == TaskStatusCompleted || task.EvidenceLocked {
		return nil, newAPIError(409, "task_locked", "已完成任务已锁定，不能修改")
	}
	changed := false
	if patch.Owner != nil {
		owner := strings.TrimSpace(*patch.Owner)
		if len([]rune(owner)) > 80 {
			return nil, newAPIError(400, "invalid_owner", "负责人不能超过 80 个字符")
		}
		task.Owner = owner
		changed = true
	}
	if patch.Evidence != nil {
		evidence := strings.TrimSpace(*patch.Evidence)
		if len([]rune(evidence)) > 2000 {
			return nil, newAPIError(400, "invalid_evidence", "完成证据不能超过 2000 个字符")
		}
		task.Evidence = evidence
		changed = true
	}
	if patch.ManualNote != nil {
		if task.NoteLocked {
			return nil, newAPIError(409, "note_locked", "人工备注已锁定，不能修改")
		}
		note := strings.TrimSpace(*patch.ManualNote)
		if note == "" {
			return nil, newAPIError(400, "invalid_note", "人工备注不能为空")
		}
		if len([]rune(note)) > 500 {
			return nil, newAPIError(400, "invalid_note", "人工备注不能超过 500 个字符")
		}
		task.ManualNote = note
		task.NoteLocked = true
		changed = true
	}
	if !changed {
		return nil, newAPIError(400, "empty_patch", "没有可更新的字段")
	}
	incident.Revision++
	task.Version = incident.Revision
	incident.UpdatedAt = s.now()
	if err := s.store.saveLocked(); err != nil {
		return nil, newAPIError(500, "persist_failed", err.Error())
	}
	return cloneIncident(incident), nil
}

func (s *Service) CompleteTask(incidentID, taskID string, request CompleteTaskRequest) (*Incident, error) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	incident := s.findIncident(incidentID)
	if incident == nil {
		return nil, newAPIError(404, "incident_not_found", "事故不存在")
	}
	task := findTask(incident, taskID)
	if task == nil {
		return nil, newAPIError(404, "task_not_found", "任务不存在")
	}
	if task.Status == TaskStatusCompleted {
		return cloneIncident(incident), nil
	}
	if phaseIndex(incident.Phase) < phaseIndex(task.Phase) {
		return nil, newAPIError(409, "phase_guard", fmt.Sprintf("任务需在“%s”阶段或之后完成", phaseLabels[task.Phase]))
	}
	owner := strings.TrimSpace(request.Owner)
	if owner == "" {
		owner = task.Owner
	}
	evidence := strings.TrimSpace(request.Evidence)
	if evidence == "" {
		evidence = task.Evidence
	}
	if owner == "" {
		return nil, newAPIError(409, "owner_required", "完成前必须指定负责人")
	}
	if evidence == "" {
		return nil, newAPIError(409, "evidence_required", "完成前必须填写完成证据")
	}
	if len([]rune(owner)) > 80 || len([]rune(evidence)) > 2000 {
		return nil, newAPIError(400, "invalid_completion", "负责人或完成证据过长")
	}
	note := strings.TrimSpace(request.ManualNote)
	setNote := false
	if request.ManualNote != "" {
		if len([]rune(note)) > 500 {
			return nil, newAPIError(400, "invalid_note", "人工备注不能超过 500 个字符")
		}
		if task.NoteLocked && task.ManualNote != note {
			return nil, newAPIError(409, "note_locked", "人工备注已锁定，不能修改")
		}
		setNote = note != "" && !task.NoteLocked
	}
	if task.Irreversible {
		if !phaseAllowsIrreversible(incident.Phase) {
			return nil, newAPIError(409, "irreversible_phase_guard", "不可逆动作只能在处置止损阶段或之后执行")
		}
		if strings.TrimSpace(request.ConfirmToken) != confirmationToken(*task) {
			return nil, newAPIError(409, "confirmation_required", "不可逆动作需要确认口令 "+confirmationToken(*task))
		}
	}
	now := s.now()
	if setNote {
		task.ManualNote = note
		task.NoteLocked = true
	}
	task.Owner = owner
	task.Evidence = evidence
	task.Status = TaskStatusCompleted
	task.CompletedAt = &now
	task.EvidenceLocked = true
	incident.Revision++
	task.Version = incident.Revision
	incident.UpdatedAt = now
	if err := s.store.saveLocked(); err != nil {
		return nil, newAPIError(500, "persist_failed", err.Error())
	}
	return cloneIncident(incident), nil
}

func (s *Service) findIncident(id string) *Incident {
	for _, incident := range s.store.state.Incidents {
		if incident.ID == id {
			return incident
		}
	}
	return nil
}

func (s *Service) recalculateTasks(incident *Incident, now time.Time) {
	_, _, _ = s.recalculateTasksWithReport(incident, now)
}

func (s *Service) recalculateTasksWithReport(incident *Incident, now time.Time) ([]string, []string, []string) {
	templates := taskTemplates[incident.Severity]
	desired := make(map[string]TaskTemplate, len(templates))
	for _, template := range templates {
		desired[template.Key] = template
	}
	existing := make(map[string]*Task, len(incident.Tasks))
	for index := range incident.Tasks {
		existing[incident.Tasks[index].Key] = &incident.Tasks[index]
	}
	added := make([]string, 0)
	removed := make([]string, 0)
	preserved := make([]string, 0)
	nextTasks := make([]Task, 0, len(templates))
	for _, template := range templates {
		if task, ok := existing[template.Key]; ok {
			wasActive := task.Active
			definitionChanged := task.Title != template.Title ||
				task.Phase != template.Phase ||
				task.Irreversible != template.Irreversible
			task.Title = template.Title
			task.Phase = template.Phase
			task.Irreversible = template.Irreversible
			task.Active = true
			if !wasActive || definitionChanged {
				task.Version = incident.Revision
			}
			if !wasActive {
				added = append(added, task.Key)
			}
			preserved = append(preserved, task.Key)
			nextTasks = append(nextTasks, *task)
			delete(existing, template.Key)
			continue
		}
		task := Task{
			ID:           "task-" + template.Key,
			Key:          template.Key,
			Title:        template.Title,
			Phase:        template.Phase,
			Owner:        template.DefaultOwner,
			Status:       TaskStatusPending,
			Version:      incident.Revision,
			Active:       true,
			Irreversible: template.Irreversible,
		}
		nextTasks = append(nextTasks, task)
		added = append(added, task.Key)
	}
	for index := range incident.Tasks {
		task := &incident.Tasks[index]
		if _, ok := desired[task.Key]; ok {
			continue
		}
		if task.Status == TaskStatusCompleted {
			task.Active = false
			nextTasks = append(nextTasks, *task)
			preserved = append(preserved, task.Key)
			continue
		}
		removed = append(removed, task.Key)
	}
	incident.Tasks = nextTasks
	incident.UpdatedAt = now
	return added, removed, preserved
}

func activeTaskKeys(incident *Incident) []string {
	keys := make([]string, 0)
	for _, task := range incident.Tasks {
		if task.Active {
			keys = append(keys, task.Key)
		}
	}
	return keys
}

func findTask(incident *Incident, id string) *Task {
	for index := range incident.Tasks {
		task := &incident.Tasks[index]
		if task.ID == id || task.Key == id {
			return task
		}
	}
	return nil
}

func newWorkflow(incidentID string) Workflow {
	now := time.Now().UTC()
	return Workflow{
		Status: WorkflowStatusNotStarted,
		Steps: []WorkflowStep{
			{
				Key:            "notify_oncall",
				Name:           "通知值班群",
				Status:         StepStatusPending,
				IdempotencyKey: incidentID + ":notify_oncall",
				UpdatedAt:      now,
			},
			{
				Key:            "create_ticket",
				Name:           "创建事故工单",
				Status:         StepStatusPending,
				IdempotencyKey: incidentID + ":create_ticket",
				UpdatedAt:      now,
			},
		},
	}
}

func newID(prefix string) string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err == nil {
		return prefix + "-" + hex.EncodeToString(raw[:])
	}
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

func cloneIncident(incident *Incident) *Incident {
	if incident == nil {
		return nil
	}
	clone := *incident
	clone.Tasks = make([]Task, len(incident.Tasks))
	for index, task := range incident.Tasks {
		clone.Tasks[index] = task
		if task.CompletedAt != nil {
			completedAt := *task.CompletedAt
			clone.Tasks[index].CompletedAt = &completedAt
		}
	}
	clone.Workflow = incident.Workflow
	clone.Workflow.Steps = make([]WorkflowStep, len(incident.Workflow.Steps))
	for index, step := range incident.Workflow.Steps {
		clone.Workflow.Steps[index] = step
		if step.Receipt != nil {
			receipt := *step.Receipt
			clone.Workflow.Steps[index].Receipt = &receipt
		}
	}
	if incident.Workflow.LastRunAt != nil {
		lastRunAt := *incident.Workflow.LastRunAt
		clone.Workflow.LastRunAt = &lastRunAt
	}
	return &clone
}
