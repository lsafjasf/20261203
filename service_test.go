package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	return NewService(store), path
}

func requireAPIError(t *testing.T, err error, code string) {
	t.Helper()
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError %q, got %v", code, err)
	}
	if apiErr.Code != code {
		t.Fatalf("expected error code %q, got %q (%s)", code, apiErr.Code, apiErr.Message)
	}
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func moveToPhase(t *testing.T, service *Service, incidentID string, target Phase) {
	t.Helper()
	for {
		incident, err := service.GetIncident(incidentID)
		if err != nil {
			t.Fatal(err)
		}
		if incident.Phase == target {
			return
		}
		next, ok := nextPhase(incident.Phase)
		if !ok {
			t.Fatalf("cannot advance beyond %s", incident.Phase)
		}
		if _, err := service.ChangePhase(incidentID, next); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSeverityRecalculationPreservesAndLocksCompletedTasks(t *testing.T) {
	service, _ := newTestService(t)
	incident, err := service.CreateIncident("支付链路响应延迟", SeveritySEV3)
	if err != nil {
		t.Fatal(err)
	}
	moveToPhase(t, service, incident.ID, PhaseMitigation)
	owner, evidence, note := "张三", "错误率已回落至基线", "人工确认无数据丢失"
	if _, err := service.UpdateTask(incident.ID, "task-verify_impact", TaskPatch{
		Owner: &owner, Evidence: &evidence, ManualNote: &note,
	}); err != nil {
		t.Fatal(err)
	}
	completed, err := service.CompleteTask(incident.ID, "task-verify_impact", CompleteTaskRequest{})
	if err != nil {
		t.Fatal(err)
	}
	verifyTask := findTask(completed, "task-verify_impact")
	if verifyTask.Status != TaskStatusCompleted || !verifyTask.EvidenceLocked || !verifyTask.NoteLocked {
		t.Fatalf("completed task was not locked: %+v", verifyTask)
	}

	upgrade, err := service.ChangeSeverity(incident.ID, SeveritySEV1)
	if err != nil {
		t.Fatal(err)
	}
	if len(upgrade.Added) != 4 {
		t.Fatalf("expected 4 added SEV1 tasks, got %v", upgrade.Added)
	}
	if !contains(upgrade.Preserved, "verify_impact") {
		t.Fatalf("completed task not reported as preserved: %v", upgrade.Preserved)
	}
	if findTask(upgrade.Incident, "task-verify_impact").Status != TaskStatusCompleted {
		t.Fatal("severity upgrade lost completed task")
	}
	upgradedTask := findTask(upgrade.Incident, "task-verify_impact")
	if upgradedTask.Title != taskTemplates[SeveritySEV1][0].Title || upgradedTask.Version != upgrade.Incident.Revision {
		t.Fatalf("upgrade did not sync task definition and version: %+v", upgradedTask)
	}
	if _, err := service.UpdateTask(incident.ID, "task-verify_impact", TaskPatch{Owner: &owner}); err == nil {
		t.Fatal("completed task edit should be rejected")
	} else {
		requireAPIError(t, err, "task_locked")
	}
	revision := upgrade.Incident.Revision
	idempotent, err := service.CompleteTask(incident.ID, "task-verify_impact", CompleteTaskRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if idempotent.Revision != revision {
		t.Fatal("repeating completion should be idempotent and not bump the revision")
	}
}

func TestRecalculationLocksCompletedItemsAndNotes(t *testing.T) {
	service, path := newTestService(t)
	incident, err := service.CreateIncident("支付链路响应延迟", SeveritySEV3)
	if err != nil {
		t.Fatal(err)
	}
	moveToPhase(t, service, incident.ID, PhaseTriage)
	owner, evidence, note := "张三", "错误率已回落至基线", "人工确认无数据丢失"
	if _, err := service.UpdateTask(incident.ID, "task-verify_impact", TaskPatch{
		Owner: &owner, Evidence: &evidence, ManualNote: &note,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CompleteTask(incident.ID, "task-verify_impact", CompleteTaskRequest{}); err != nil {
		t.Fatal(err)
	}

	if _, err := service.UpdateTask(incident.ID, "task-verify_impact", TaskPatch{Owner: &owner}); err == nil {
		t.Fatal("completed task edit should be rejected")
	} else {
		requireAPIError(t, err, "task_locked")
	}
	upgrade, err := service.ChangeSeverity(incident.ID, SeveritySEV1)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(upgrade.Preserved, "verify_impact") {
		t.Fatalf("completed task not preserved on upgrade: %v", upgrade.Preserved)
	}
	securityOwner, securityEvidence := "安全组", "未发现数据泄露"
	if _, err := service.CompleteTask(incident.ID, "task-security_review", CompleteTaskRequest{
		Owner: securityOwner, Evidence: securityEvidence,
	}); err != nil {
		t.Fatal(err)
	}
	downgrade, err := service.ChangeSeverity(incident.ID, SeveritySEV3)
	if err != nil {
		t.Fatal(err)
	}
	security := findTask(downgrade.Incident, "task-security_review")
	if security == nil || security.Active || security.Status != TaskStatusCompleted {
		t.Fatalf("downgraded completed item should stay as locked history: %+v", security)
	}
	if findTask(downgrade.Incident, "task-verify_impact").Status != TaskStatusCompleted {
		t.Fatal("downgrade lost a task still required by SEV3")
	}

	otherNote := "第一条人工备注"
	if _, err := service.UpdateTask(incident.ID, "task-name_commander", TaskPatch{ManualNote: &otherNote}); err != nil {
		t.Fatal(err)
	}
	secondNote := "尝试覆盖"
	if _, err := service.UpdateTask(incident.ID, "task-name_commander", TaskPatch{ManualNote: &secondNote}); err == nil {
		t.Fatal("second note edit should be rejected")
	} else {
		requireAPIError(t, err, "note_locked")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	saved := state.Incidents[0]
	savedTask := findTask(saved, "task-verify_impact")
	if savedTask.Owner != owner || savedTask.Evidence != evidence || savedTask.ManualNote != note {
		t.Fatalf("task details not persisted: %+v", savedTask)
	}
	if savedTask.Version <= 0 || saved.Revision <= 0 {
		t.Fatalf("task version not persisted: task=%d incident=%d", savedTask.Version, saved.Revision)
	}
}

func TestPhaseAndIrreversibleActionGuards(t *testing.T) {
	service, _ := newTestService(t)
	incident, err := service.CreateIncident("数据库主节点故障", SeveritySEV2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ChangePhase(incident.ID, PhaseMitigation); err == nil {
		t.Fatal("phase transition should not skip the triage stage")
	} else {
		requireAPIError(t, err, "invalid_phase_transition")
	}
	evidence := "已保留现场日志与回滚点"
	if _, err := service.CompleteTask(incident.ID, "task-restart_primary", CompleteTaskRequest{
		Evidence: evidence, ConfirmToken: confirmationToken(Task{Key: "restart_primary"}),
	}); err == nil {
		t.Fatal("task completion should be blocked before its phase")
	} else {
		requireAPIError(t, err, "phase_guard")
	}
	moveToPhase(t, service, incident.ID, PhaseMitigation)
	if _, err := service.CompleteTask(incident.ID, "task-restart_primary", CompleteTaskRequest{
		Evidence: evidence,
	}); err == nil {
		t.Fatal("irreversible task should require its confirmation token")
	} else {
		requireAPIError(t, err, "confirmation_required")
	}
	if _, err := service.CompleteTask(incident.ID, "task-restart_primary", CompleteTaskRequest{
		Evidence: evidence, ConfirmToken: "CONFIRM-WRONG",
	}); err == nil {
		t.Fatal("wrong irreversible confirmation token should be rejected")
	} else {
		requireAPIError(t, err, "confirmation_required")
	}
	completed, err := service.CompleteTask(incident.ID, "task-restart_primary", CompleteTaskRequest{
		Evidence: evidence, ConfirmToken: "CONFIRM-RESTART_PRIMARY",
		ManualNote: "回滚点为上一稳定版本，已通知数据库负责人",
	})
	if err != nil {
		t.Fatal(err)
	}
	task := findTask(completed, "task-restart_primary")
	if task.Status != TaskStatusCompleted || !task.EvidenceLocked || !task.NoteLocked {
		t.Fatalf("confirmed irreversible task was not locked: %+v", task)
	}
}

func TestWorkflowRetriesOnlyFailedStepsIdempotently(t *testing.T) {
	cases := []struct {
		name    string
		failKey string
	}{
		{name: "notification fails", failKey: "notify_oncall"},
		{name: "ticket creation fails", failKey: "create_ticket"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			service, path := newTestService(t)
			incident, err := service.CreateIncident("外部依赖故障", SeveritySEV1)
			if err != nil {
				t.Fatal(err)
			}
			first, err := service.ExecuteWorkflow(incident.ID, WorkflowRequest{
				SimulateFailure: []string{testCase.failKey},
			}, false)
			if err != nil {
				t.Fatal(err)
			}
			if first.Incident.Workflow.Status != WorkflowStatusPartial {
				t.Fatalf("expected partial failure, got %s", first.Incident.Workflow.Status)
			}
			if len(service.ExternalActions()) != 1 {
				t.Fatalf("only the successful step should reach external mock, got %+v", service.ExternalActions())
			}

			retry, err := service.ExecuteWorkflow(incident.ID, WorkflowRequest{}, true)
			if err != nil {
				t.Fatal(err)
			}
			if len(retry.Retried) != 1 || retry.Retried[0] != testCase.failKey {
				t.Fatalf("retry must target only failed step %q, got %v", testCase.failKey, retry.Retried)
			}
			if retry.Incident.Workflow.Status != WorkflowStatusCompleted {
				t.Fatalf("workflow should complete after retry, got %s", retry.Incident.Workflow.Status)
			}
			if len(service.ExternalActions()) != 2 {
				t.Fatalf("retry should create exactly one new external action, got %+v", service.ExternalActions())
			}

			duplicate, err := service.ExecuteWorkflow(incident.ID, WorkflowRequest{}, true)
			if err != nil {
				t.Fatal(err)
			}
			if len(duplicate.Retried) != 0 {
				t.Fatalf("duplicate retry should not rerun completed steps: %v", duplicate.Retried)
			}
			if len(service.ExternalActions()) != 2 {
				t.Fatalf("duplicate retry duplicated an external action: %+v", service.ExternalActions())
			}

			reloaded, err := NewStore(path)
			if err != nil {
				t.Fatal(err)
			}
			persisted := NewService(reloaded).ExternalActions()
			if len(persisted) != 2 || len(reloaded.state.Incidents[0].Workflow.Steps) != 2 {
				t.Fatalf("workflow state not persisted correctly: actions=%+v", persisted)
			}
			for _, receipt := range persisted {
				if receipt.IdempotencyKey == "" || receipt.Reference == "" {
					t.Fatalf("receipt missing idempotency data: %+v", receipt)
				}
			}
		})
	}
}
