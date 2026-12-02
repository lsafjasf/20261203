package diag

import (
	"fmt"
	"strings"
	"time"
)

func (s *Service) Get(id string) (*Case, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.Get(id)
}

func (s *Service) List() ([]*Case, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.List()
}

func (s *Service) AddAttempt(caseID string, input AttemptInput) (*Case, error) {
	input.Outcome = strings.ToLower(strings.TrimSpace(input.Outcome))
	if !validOutcome(input.Outcome) {
		return nil, fmt.Errorf("outcome must be passed, failed, partial, or blocked")
	}
	if input.DurationMS < 0 {
		return nil, fmt.Errorf("durationMs cannot be negative")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	item, err := s.store.Get(caseID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	environment := input.Environment
	if !environment.HasDetails() {
		environment = item.LatestEnvironment()
	}
	environment = item.NoteEnvironment(s.canonicalEnvironment(item, environment))
	code := s.resolveCode(input.Code, now)
	startedAt := input.StartedAt
	if startedAt.IsZero() {
		startedAt = now
	} else {
		startedAt = startedAt.UTC()
	}
	attemptID := makeID("attempt")
	attempt := Attempt{
		ID:          attemptID,
		Name:        strings.TrimSpace(input.Name),
		Step:        strings.TrimSpace(input.Step),
		Outcome:     input.Outcome,
		ErrorText:   strings.TrimSpace(input.ErrorText),
		DurationMS:  input.DurationMS,
		StartedAt:   startedAt,
		Environment: environment,
		Code:        code,
		RetryOf:     strings.TrimSpace(input.RetryOf),
		EvidenceIDs: []string{},
	}
	if attempt.Name == "" {
		attempt.Name = fmt.Sprintf("尝试 %d", len(item.Attempts)+1)
	}

	evidenceInputs := input.Evidence
	if len(evidenceInputs) == 0 && (input.Outcome == "failed" || input.Outcome == "partial") && attempt.ErrorText != "" {
		evidenceInputs = []EvidenceInput{{
			Kind:    "log",
			Summary: "尝试失败输出",
			Content: attempt.ErrorText,
		}}
	}
	for _, evidenceInput := range evidenceInputs {
		evidence, buildErr := s.buildEvidence(evidenceInput, attemptID, environment, code, now)
		if buildErr != nil {
			return nil, buildErr
		}
		item.Evidence = append(item.Evidence, evidence)
		attempt.EvidenceIDs = append(attempt.EvidenceIDs, evidence.ID)
	}

	baseID := attempt.RetryOf
	if baseID == "" && len(item.Attempts) > 0 {
		baseID = item.Attempts[len(item.Attempts)-1].ID
		attempt.RetryOf = baseID
	}
	if baseID != "" {
		base, found := item.AttemptByID(baseID)
		if !found {
			return nil, fmt.Errorf("retryOf attempt %s not found", baseID)
		}
		diff := retryDifference(base, attempt)
		attempt.RetryDiff = &diff
	}

	item.Attempts = append(item.Attempts, attempt)
	item.UpdatedAt = now
	s.expireOrRefresh(item, code, now)
	if err := s.store.Save(item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *Service) AddEvidence(caseID string, input AddEvidenceInput) (*Case, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, err := s.store.Get(caseID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	environment := input.Environment
	code := input.Code
	if attemptID := strings.TrimSpace(input.AttemptID); attemptID != "" {
		attempt, found := item.AttemptByID(attemptID)
		if !found {
			return nil, fmt.Errorf("attempt %s not found", attemptID)
		}
		if !environment.HasDetails() {
			environment = attempt.Environment
		}
		if strings.TrimSpace(code.Revision) == "" {
			code = attempt.Code
		}
	}
	if !environment.HasDetails() {
		environment = item.LatestEnvironment()
	}
	environment = item.NoteEnvironment(s.canonicalEnvironment(item, environment))
	code = s.resolveCode(code, now)
	evidence, err := s.buildEvidence(EvidenceInput{Kind: input.Kind, Summary: input.Summary, Content: input.Content}, strings.TrimSpace(input.AttemptID), environment, code, now)
	if err != nil {
		return nil, err
	}
	item.Evidence = append(item.Evidence, evidence)
	if attemptID := evidence.AttemptID; attemptID != "" {
		for index := range item.Attempts {
			if item.Attempts[index].ID == attemptID {
				item.Attempts[index].EvidenceIDs = append(item.Attempts[index].EvidenceIDs, evidence.ID)
				break
			}
		}
	}
	item.UpdatedAt = now
	if item.Analysis != nil && item.Analysis.CodeRevision != code.Revision {
		item.MarkAnalysisStale(fmt.Sprintf("新证据来自代码版本 %s，旧分析基于 %s。", code.ShortRevision(), item.Analysis.CodeRevision), now)
	}
	if err := s.store.Save(item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *Service) UpdateRepair(caseID string, input RepairInput) (*Case, error) {
	input.Status = strings.ToLower(strings.TrimSpace(input.Status))
	if !validRepairStatus(input.Status) {
		return nil, fmt.Errorf("repair status must be open, investigating, fixed, verified, or needs-reverify")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	item, err := s.store.Get(caseID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	summary := strings.TrimSpace(input.Summary)
	if summary == "" {
		summary = "修复状态更新为 " + input.Status
	}
	item.Repair.Status = input.Status
	item.Repair.Summary = summary
	item.Repair.UpdatedAt = now
	item.Repair.History = append(item.Repair.History, RepairEvent{
		Status: input.Status, Summary: summary, UpdatedAt: now,
	})
	item.UpdatedAt = now
	if err := s.store.Save(item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *Service) Reanalyze(caseID string, input ReanalyzeInput) (*Case, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, err := s.store.Get(caseID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	code := input.Code
	if strings.TrimSpace(code.Revision) == "" {
		code = s.currentCode
	} else {
		code = s.resolveCode(code, now)
	}
	s.refreshAnalysis(item, code, now)
	item.UpdatedAt = now
	if err := s.store.Save(item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *Service) buildEvidence(input EvidenceInput, attemptID string, environment Environment, code CodeVersion, now time.Time) (Evidence, error) {
	input.Kind = strings.ToLower(strings.TrimSpace(input.Kind))
	if input.Kind == "" {
		input.Kind = "note"
	}
	input.Summary = strings.TrimSpace(input.Summary)
	input.Content = strings.TrimSpace(input.Content)
	if input.Content == "" && input.Summary == "" {
		return Evidence{}, fmt.Errorf("evidence requires content or summary")
	}
	if input.Summary == "" {
		input.Summary = "复现证据"
	}
	return Evidence{
		ID:          makeID("evidence"),
		AttemptID:   attemptID,
		Kind:        input.Kind,
		Summary:     input.Summary,
		Content:     input.Content,
		Environment: environment,
		Code:        code,
		CapturedAt:  now,
	}, nil
}

func (s *Service) expireOrRefresh(item *Case, code CodeVersion, now time.Time) {
	if item.Analysis != nil && item.Analysis.Stale {
		return
	}
	if item.Analysis != nil && item.Analysis.CodeRevision != code.Revision {
		item.MarkAnalysisStale(
			fmt.Sprintf("尝试运行于代码版本 %s，旧分析基于 %s。", code.ShortRevision(), item.Analysis.CodeRevision),
			now,
		)
		return
	}
	s.refreshAnalysis(item, code, now)
}

func retryDifference(base, retry Attempt) RetryDiff {
	changes := compareEnvironment(base.Environment, retry.Environment)
	codeChanged := base.Code.Revision != retry.Code.Revision ||
		base.Code.Branch != retry.Code.Branch ||
		base.Code.Dirty != retry.Code.Dirty
	outcomeChanged := base.Outcome != retry.Outcome
	diff := RetryDiff{
		BaseAttemptID:      base.ID,
		BaseOutcome:        base.Outcome,
		Outcome:            retry.Outcome,
		OutcomeChanged:     outcomeChanged,
		CodeChanged:        codeChanged,
		EnvironmentChanges: changes,
	}
	parts := make([]string, 0, 3)
	if outcomeChanged {
		parts = append(parts, fmt.Sprintf("结果 %s → %s", base.Outcome, retry.Outcome))
	}
	if codeChanged {
		parts = append(parts, fmt.Sprintf("代码版本 %s → %s", base.Code.ShortRevision(), retry.Code.ShortRevision()))
	}
	if len(changes) > 0 {
		parts = append(parts, fmt.Sprintf("%d 个环境字段变化", len(changes)))
	}
	if len(parts) == 0 {
		parts = append(parts, "结果、环境与代码版本一致")
	}
	diff.Summary = strings.Join(parts, "；")
	return diff
}

func compareEnvironment(base, retry Environment) []FieldChange {
	fields := []struct {
		name       string
		baseValue  string
		retryValue string
	}{
		{"id", base.ID, retry.ID},
		{"os", base.OS, retry.OS},
		{"arch", base.Arch, retry.Arch},
		{"goVersion", base.GoVersion, retry.GoVersion},
		{"serviceVersion", base.ServiceVersion, retry.ServiceVersion},
		{"host", base.Host, retry.Host},
	}
	changes := make([]FieldChange, 0, len(fields))
	for _, field := range fields {
		if field.baseValue != field.retryValue {
			changes = append(changes, FieldChange{Field: field.name, Base: field.baseValue, Retry: field.retryValue})
		}
	}
	return changes
}

func validOutcome(value string) bool {
	switch value {
	case "passed", "failed", "partial", "blocked":
		return true
	default:
		return false
	}
}

func validRepairStatus(value string) bool {
	switch value {
	case "open", "investigating", "fixed", "verified", "needs-reverify":
		return true
	default:
		return false
	}
}
