package refactor

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

type RunOptions struct {
	FailAtStepID string
}

type SafetyError struct {
	Report SafetyReport
}

func (e SafetyError) Error() string {
	return "safety checkpoint validation failed"
}

type Executor struct {
	mu      sync.Mutex
	store   *Store
	mock    LocalMock
	updater *IncrementalUpdater
}

func NewExecutor(store *Store, mock LocalMock, updater *IncrementalUpdater) *Executor {
	return &Executor{store: store, mock: mock, updater: updater}
}

func (e *Executor) Execute(ctx context.Context, planID string, opts RunOptions) (ExecutionResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	plan, err := e.store.GetPlan(planID)
	if err != nil {
		return ExecutionResult{}, err
	}
	if report := ValidateSafety(plan); !report.OK {
		return ExecutionResult{}, SafetyError{Report: report}
	}
	now := time.Now().UTC()
	result := ExecutionResult{PlanID: plan.ID, StartedAt: now, Steps: []StepResult{}, ConfirmedReused: []string{}}
	if plan.Status == StatusCompleted {
		for _, step := range plan.Steps {
			result.ConfirmedReused = append(result.ConfirmedReused, step.ID)
		}
		result.Status = StatusCompleted
		result.CompletedAt = time.Now().UTC()
		result.Message = "all steps are already confirmed; nothing was replayed"
		return result, nil
	}

	plan.Attempt++
	plan.Status = StatusRunning
	plan.CurrentStepID = ""
	for i := range plan.Steps {
		if plan.Steps[i].Status == StepRunning {
			plan.Steps[i].Status = StepPending
		}
	}
	if err := e.store.SavePlan(plan); err != nil {
		return result, err
	}
	result.RunID = fmt.Sprintf("run-%s-%d", plan.ID, plan.Attempt)
	e.record(plan.ID, "run.started", fmt.Sprintf("run %s started; confirmed gates will be reused", result.RunID), "", "info")

	for i := range plan.Steps {
		step := &plan.Steps[i]
		if step.Status == StepConfirmed {
			result.ConfirmedReused = append(result.ConfirmedReused, step.ID)
			e.record(plan.ID, "step.reused", "confirmed step was not replayed", step.ID, "info")
			continue
		}
		point, err := e.createCheckpoint(&plan, step)
		if err != nil {
			return result, err
		}
		step.Status = StepRunning
		plan.CurrentStepID = step.ID
		if err := e.store.SavePlan(plan); err != nil {
			return result, err
		}
		e.record(plan.ID, "step.started", fmt.Sprintf("checkpoint %s created", point.ID), step.ID, "info")

		stepResult, runErr := e.executeStep(ctx, plan, step, result.RunID, opts.FailAtStepID == step.ID)
		if runErr == nil && opts.FailAtStepID == step.ID {
			runErr = fmt.Errorf("simulated failure at %s", step.ID)
		}
		if runErr != nil {
			e.rollback(&plan, *step, point)
			result.Status = StatusFailed
			result.FailedStepID = step.ID
			result.RollbackPointID = point.ID
			result.CheckpointStepID = step.ID
			result.CompletedAt = time.Now().UTC()
			result.Message = fmt.Sprintf("step %s failed; rolled back to the nearest checkpoint", step.ID)
			return result, nil
		}

		step.Status = StepConfirmed
		if step.Order > plan.LastConfirmed {
			plan.LastConfirmed = step.Order
		}
		plan.CurrentStepID = ""
		stepResult.Status = string(StepConfirmed)
		result.Steps = append(result.Steps, stepResult)
		if err := e.store.SavePlan(plan); err != nil {
			return result, err
		}
		e.record(plan.ID, "step.confirmed", stepResult.Message, step.ID, "success")
	}

	plan.Status = StatusCompleted
	plan.CurrentStepID = ""
	if err := e.store.SavePlan(plan); err != nil {
		return result, err
	}
	result.Status = StatusCompleted
	result.CompletedAt = time.Now().UTC()
	result.Message = fmt.Sprintf("all %d steps confirmed", len(plan.Steps))
	e.record(plan.ID, "run.completed", result.Message, "", "success")
	return result, nil
}

func (e *Executor) createCheckpoint(plan *Plan, step *PlanStep) (RollbackPoint, error) {
	now := time.Now().UTC()
	snapshot := DependencySnapshot{
		ID:        fmt.Sprintf("snap-%s-%d-%d", plan.ID, plan.Attempt, step.Order),
		PlanID:    plan.ID,
		StepID:    step.ID,
		CreatedAt: now,
		Entries:   append([]Dependency(nil), plan.Dependencies...),
	}
	snapshot.Hash = hashValue(snapshot.Entries)
	if err := e.store.AddSnapshot(snapshot); err != nil {
		return RollbackPoint{}, err
	}

	codeState := e.updater.SnapshotState()
	point := RollbackPoint{
		ID:                   fmt.Sprintf("rb-%s-%d-%d", plan.ID, plan.Attempt, step.Order),
		PlanID:               plan.ID,
		StepID:               step.ID,
		Sequence:             len(e.store.Rollbacks(plan.ID)) + 1,
		CreatedAt:            now,
		Reason:               "before executing " + step.ID,
		Status:               "active",
		DependencySnapshotID: snapshot.ID,
		ConfirmedStepIDs:     confirmedStepIDs(plan.Steps),
		VerificationTaskIDs:  verificationTaskIDs(e.store.Verifications(plan.ID)),
		CodeRevisions:        revisionsFromState(codeState),
		CodeHashes:           hashesFromState(codeState),
		PlanStatus:           plan.Status,
		LastConfirmed:        plan.LastConfirmed,
	}
	if err := e.store.AddRollback(point); err != nil {
		return RollbackPoint{}, err
	}
	plan.LastCheckpointID = point.ID
	step.LastCheckpointID = point.ID
	return point, nil
}

func (e *Executor) executeStep(ctx context.Context, plan Plan, step *PlanStep, runID string, simulateFailure bool) (StepResult, error) {
	if err := ctx.Err(); err != nil {
		return StepResult{StepID: step.ID, Status: "failed", Message: err.Error()}, err
	}
	result := StepResult{StepID: step.ID, Status: "running"}
	switch step.Type {
	case "code-update":
		recomputed, err := e.updater.Recompute(step.AffectedLocationIDs)
		if err != nil {
			return result, err
		}
		step.RecomputedLocationIDs = recomputed
		result.Recomputed = recomputed
		result.Message = fmt.Sprintf("recomputed %d affected locations only", len(recomputed))
	case "verify":
		output, err := e.runVerifications(ctx, plan, step, runID, simulateFailure)
		result.Verification = output
		if err != nil {
			return result, err
		}
		result.Message = output
	case "external":
		cached, output, err := e.runExternal(ctx, plan, *step)
		result.Idempotent = true
		result.Verification = output
		if err != nil {
			return result, err
		}
		if cached {
			result.Message = "reused completed idempotent external result"
		} else {
			result.Message = "external result committed with stable idempotency key"
		}
	default:
		return result, fmt.Errorf("unsupported step type %q", step.Type)
	}
	if simulateFailure {
		return result, fmt.Errorf("simulated failure at %s", step.ID)
	}
	return result, nil
}

func (e *Executor) runVerifications(ctx context.Context, plan Plan, step *PlanStep, runID string, simulateFailure bool) (string, error) {
	validations := make(map[string]Verification, len(plan.ValidationOrder))
	for _, validation := range plan.ValidationOrder {
		validations[validation.ID] = validation
	}
	outputs := []string{}
	for _, id := range step.VerificationIDs {
		validation, ok := validations[id]
		if !ok {
			return "", fmt.Errorf("verification %q is not in local mock order", id)
		}
		task := VerificationTask{
			ID:        fmt.Sprintf("task-%s-%d-%s", plan.ID, plan.Attempt, validation.ID),
			PlanID:    plan.ID,
			StepID:    step.ID,
			Name:      validation.Name,
			Kind:      validation.Kind,
			Command:   validation.Command,
			Status:    "running",
			CreatedAt: time.Now().UTC(),
		}
		if err := e.store.AddVerification(task); err != nil {
			return "", err
		}
		if simulateFailure {
			output := "simulated verification failure; checkpoint restoration required"
			if err := e.store.UpdateVerification(task.ID, "failed", output); err != nil {
				return "", err
			}
			return output, fmt.Errorf("verification %s failed", validation.Name)
		}
		output, err := e.mock.Verify(ctx, task)
		if err != nil {
			_ = e.store.UpdateVerification(task.ID, "failed", err.Error())
			return "", err
		}
		if err := e.store.UpdateVerification(task.ID, "passed", output); err != nil {
			return "", err
		}
		outputs = append(outputs, output)
	}
	return strings.Join(outputs, "; "), nil
}

func (e *Executor) runExternal(ctx context.Context, plan Plan, step PlanStep) (bool, string, error) {
	if record, ok := e.store.GetIdempotency(step.IdempotencyKey); ok && record.Status == "completed" {
		return true, record.Result, nil
	}
	payload := map[string]any{
		"planId": plan.ID, "stepId": step.ID, "dependencies": plan.Dependencies,
	}
	external, err := e.mock.CallExternal(ctx, step.IdempotencyKey, payload)
	if err != nil {
		return false, "", err
	}
	record := IdempotencyRecord{
		Key: step.IdempotencyKey, PlanID: plan.ID, StepID: step.ID,
		Status: "completed", Result: external.Body, Fingerprint: hashValue(payload),
		CreatedAt: time.Now().UTC(),
	}
	if err := e.store.SaveIdempotency(record); err != nil {
		return false, "", err
	}
	return false, external.Body, nil
}

func (e *Executor) rollback(plan *Plan, failed PlanStep, point RollbackPoint) {
	if len(point.CodeHashes) > 0 {
		state := make(map[string]CodeUnit, len(point.CodeRevisions))
		for id, revision := range point.CodeRevisions {
			state[id] = CodeUnit{ID: id, Revision: revision, Hash: point.CodeHashes[id]}
		}
		e.updater.RestoreState(state)
	} else {
		e.updater.Restore(point.CodeRevisions)
	}
	for i := range plan.Steps {
		step := &plan.Steps[i]
		if step.Status == StepConfirmed {
			continue
		}
		if step.ID == failed.ID {
			step.Status = StepFailed
		} else {
			step.Status = StepPending
		}
	}
	plan.Status = StatusFailed
	plan.CurrentStepID = failed.ID
	plan.LastConfirmed = point.LastConfirmed
	plan.LastCheckpointID = point.ID
	_ = e.store.UpdateRollback(point.ID, "restored")
	_ = e.store.SavePlan(*plan)
	e.record(plan.ID, "rollback.restored", fmt.Sprintf("restored checkpoint %s; confirmed steps remain frozen", point.ID), failed.ID, "warning")
}

func (e *Executor) record(planID, eventType, message, stepID, level string) {
	_ = e.store.AddEvent(Event{
		ID:        "evt-" + hashValue(fmt.Sprintf("%s:%s:%s:%d", planID, eventType, stepID, time.Now().UnixNano())),
		PlanID:    planID,
		Type:      eventType,
		Message:   message,
		StepID:    stepID,
		Level:     level,
		CreatedAt: time.Now().UTC(),
	})
}

func confirmedStepIDs(steps []PlanStep) []string {
	out := []string{}
	for _, step := range steps {
		if step.Status == StepConfirmed {
			out = append(out, step.ID)
		}
	}
	return out
}

func verificationTaskIDs(tasks []VerificationTask) []string {
	out := make([]string, 0, len(tasks))
	for _, task := range tasks {
		out = append(out, task.ID)
	}
	return out
}

func revisionsFromState(state map[string]CodeUnit) map[string]int {
	out := make(map[string]int, len(state))
	for id, unit := range state {
		out[id] = unit.Revision
	}
	return out
}

func hashesFromState(state map[string]CodeUnit) map[string]string {
	out := make(map[string]string, len(state))
	for id, unit := range state {
		out[id] = unit.Hash
	}
	return out
}
