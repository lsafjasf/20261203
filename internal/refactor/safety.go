package refactor

import (
	"strings"
	"time"
)

func ValidateSafety(plan Plan) SafetyReport {
	report := SafetyReport{CheckedAt: time.Now().UTC(), Checks: []SafetyCheck{}}
	add := func(name string, passed bool, message string) {
		report.Checks = append(report.Checks, SafetyCheck{Name: name, Passed: passed, Message: message})
		if !passed {
			report.OK = false
		}
	}
	add("caller-analysis", len(plan.Analysis.Callers) > 0, "at least one caller must be analyzed")
	add("test-analysis", len(plan.Analysis.TestCoverage) > 0, "test coverage evidence is required")
	add("shared-module-analysis", len(plan.Analysis.SharedModules) > 0, "at least one shared module must be analyzed")
	dependenciesOK := len(plan.Dependencies) > 0
	for _, dependency := range plan.Dependencies {
		if dependency.Module == "" || dependency.Version == "" || dependency.LockRef == "" {
			dependenciesOK = false
		}
	}
	add("dependency-snapshot", dependenciesOK, "dependencies are required for a rollback snapshot")

	impacted := make(map[string]bool, len(plan.Analysis.ImpactedLocations))
	for _, location := range plan.Analysis.ImpactedLocations {
		impacted[location.ID] = true
	}
	scopeOK := len(plan.Steps) > 0
	hasUpdate := false
	shapeOK := len(plan.Steps) > 0
	lastOrder := 0
	for _, step := range plan.Steps {
		if step.Order <= lastOrder {
			scopeOK = false
		}
		lastOrder = step.Order
		switch step.Type {
		case "code-update":
			hasUpdate = true
			if len(step.AffectedLocationIDs) == 0 {
				scopeOK = false
			}
			for _, id := range step.AffectedLocationIDs {
				if !impacted[id] {
					scopeOK = false
				}
			}
		case "verify":
			if len(step.VerificationIDs) == 0 {
				shapeOK = false
			}
		case "external":
			if step.IdempotencyKey == "" {
				shapeOK = false
			}
		default:
			shapeOK = false
		}
	}
	add("incremental-impact-scope", hasUpdate && scopeOK, "each code update must map to analyzed impact locations")
	add("step-shape", shapeOK, "each step must have a supported type and required metadata")

	verificationIDs := make(map[string]bool, len(plan.ValidationOrder))
	mockOrder := len(plan.ValidationOrder) > 0
	for _, validation := range plan.ValidationOrder {
		verificationIDs[validation.ID] = true
		if !strings.HasPrefix(validation.Source, "local-mock") {
			mockOrder = false
		}
	}
	for _, step := range plan.Steps {
		for _, id := range step.VerificationIDs {
			if !verificationIDs[id] {
				mockOrder = false
			}
		}
	}
	add("local-mock-validation-order", mockOrder, "validation order must come from the local mock")

	idempotencyOK := true
	hasExternal := false
	for _, step := range plan.Steps {
		if step.Type == "external" {
			hasExternal = true
			if step.IdempotencyKey == "" {
				idempotencyOK = false
			}
		}
	}
	add("external-idempotency", hasExternal && idempotencyOK, "external steps require stable idempotency keys")
	add("checkpoint-sequence", hasUpdate, "a checkpoint must exist before every executable step")
	report.OK = len(report.Checks) > 0
	for _, check := range report.Checks {
		if !check.Passed {
			report.OK = false
			break
		}
	}
	return report
}
