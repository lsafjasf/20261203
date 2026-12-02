package service

import (
	"fmt"
	"strings"
	"time"

	"defectreview/internal/matching"
	"defectreview/internal/model"
)

type Decision struct {
	Field  string `json:"field"`
	Action string `json:"action"`
	Value  string `json:"value,omitempty"`
	Lock   bool   `json:"lock,omitempty"`
}

type ReviewInput struct {
	Actor     string     `json:"actor"`
	Decisions []Decision `json:"decisions"`
}

type ReviewResult struct {
	Report  *model.Report `json:"report"`
	Applied []string      `json:"applied"`
}

func canonicalField(raw string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(raw))
	if model.IsField(key) {
		return key, true
	}
	field, ok := fieldAliases[key]
	return field, ok
}

func (s *Service) Review(reportID string, input ReviewInput) (*ReviewResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	report := s.findReportLocked(reportID)
	if report == nil {
		return nil, model.ErrNotFound
	}
	if len(input.Decisions) == 0 {
		return nil, fmt.Errorf("%w: at least one decision is required", model.ErrInvalid)
	}
	if input.Actor == "" {
		input.Actor = "reviewer"
	}
	type prepared struct {
		field  string
		action string
		value  string
		lock   bool
	}
	items := make([]prepared, 0, len(input.Decisions))
	for _, decision := range input.Decisions {
		field, ok := canonicalField(decision.Field)
		if !ok {
			return nil, fmt.Errorf("%w: unknown field %q", model.ErrInvalid, decision.Field)
		}
		action := strings.ToLower(strings.TrimSpace(decision.Action))
		state := report.Fields[field]
		if state == nil {
			state = &model.FieldState{}
			report.Fields[field] = state
		}
		value := strings.TrimSpace(decision.Value)
		switch action {
		case "accept":
			if state.Suggestion == nil || state.Suggestion.Value == "" {
				return nil, fmt.Errorf("%w: no mock suggestion for %s", model.ErrInvalid, field)
			}
			if state.Locked {
				return nil, fmt.Errorf("%w: %s", model.ErrLocked, field)
			}
		case "reject":
			if state.Suggestion == nil {
				return nil, fmt.Errorf("%w: no mock suggestion for %s", model.ErrInvalid, field)
			}
			if state.Locked {
				return nil, fmt.Errorf("%w: %s", model.ErrLocked, field)
			}
		case "confirm":
			if state.Value == "" {
				return nil, fmt.Errorf("%w: cannot confirm empty field %s", model.ErrInvalid, field)
			}
		case "lock":
			if state.Value == "" && value == "" {
				return nil, fmt.Errorf("%w: cannot lock empty field %s", model.ErrInvalid, field)
			}
		case "unlock":
		case "edit":
			if value == "" {
				return nil, fmt.Errorf("%w: edit requires a value for %s", model.ErrInvalid, field)
			}
			if state.Locked {
				return nil, fmt.Errorf("%w: %s", model.ErrLocked, field)
			}
		case "clear":
			if state.Locked {
				return nil, fmt.Errorf("%w: %s", model.ErrLocked, field)
			}
		default:
			return nil, fmt.Errorf("%w: unknown action %q", model.ErrInvalid, action)
		}
		items = append(items, prepared{field: field, action: action, value: value, lock: decision.Lock})
	}

	applied := make([]string, 0, len(items))
	keyChanged := false
	now := s.now()
	for _, item := range items {
		field := report.Fields[item.field]
		switch item.action {
		case "accept":
			value := field.Suggestion.Value
			if item.value != "" {
				value = item.value
			}
			setManualValue(field, value, "mock:"+input.Actor, now)
			field.Suggestion.Status = model.SuggestionAccepted
			if item.lock {
				field.Locked = true
			}
			keyChanged = keyChanged || item.field == model.FieldTitle || item.field == model.FieldDescription
			s.resolveConflictsForFieldLocked(report, item.field, input.Actor, "mock_accepted")
		case "reject":
			field.Suggestion.Status = model.SuggestionRejected
		case "confirm":
			field.Confirmed = true
			field.UpdatedAt = now
		case "lock":
			if item.value != "" {
				setManualValue(field, item.value, "manual:"+input.Actor, now)
			}
			field.Locked = true
			field.Confirmed = true
			field.UpdatedAt = now
			keyChanged = keyChanged || (item.field == model.FieldTitle || item.field == model.FieldDescription) && item.value != ""
		case "unlock":
			field.Locked = false
			field.UpdatedAt = now
		case "edit":
			setManualValue(field, item.value, "manual:"+input.Actor, now)
			if item.lock {
				field.Locked = true
			}
			keyChanged = keyChanged || item.field == model.FieldTitle || item.field == model.FieldDescription
			s.resolveConflictsForFieldLocked(report, item.field, input.Actor, "manual_edit")
		case "clear":
			field.Value = ""
			field.Source = ""
			field.SourceID = ""
			field.Confirmed = false
			field.UpdatedAt = now
			field.Suggestion = nil
			keyChanged = keyChanged || item.field == model.FieldTitle || item.field == model.FieldDescription
			s.resolveConflictsForFieldLocked(report, item.field, input.Actor, "cleared")
		}
		applied = append(applied, item.field+"="+item.action)
	}
	if keyChanged {
		report.MatchKey, report.MatchBasis = matching.Key(report.FieldValue(model.FieldTitle), report.FieldValue(model.FieldDescription))
	}
	s.enrichLocked(report, false)
	reason := "review:" + strings.Join(applied, ",")
	if err := s.commitLocked(report, reason, input.Actor); err != nil {
		return nil, err
	}
	return &ReviewResult{Report: model.CloneReport(report), Applied: applied}, nil
}

func setManualValue(field *model.FieldState, value, source string, now time.Time) {
	field.Value = value
	field.Source = source
	field.SourceID = ""
	field.Confirmed = true
	field.UpdatedAt = now
	if field.Suggestion != nil {
		field.Suggestion.Status = model.SuggestionSuperseded
	}
}

func (s *Service) resolveConflictsForFieldLocked(report *model.Report, field, actor, resolution string) {
	now := s.now()
	for i := range report.Conflicts {
		conflict := &report.Conflicts[i]
		if conflict.Field == field && conflict.Status == model.ConflictOpen {
			conflict.Status = model.ConflictResolved
			conflict.Resolution = resolution
			conflict.ResolvedBy = actor
			conflict.ResolvedAt = &now
		}
	}
}

func (s *Service) RegenerateSuggestions(reportID, actor string) (*model.Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	report := s.findReportLocked(reportID)
	if report == nil {
		return nil, model.ErrNotFound
	}
	if actor == "" {
		actor = "system"
	}
	s.enrichLocked(report, true)
	if err := s.commitLocked(report, "mock_enrich", actor); err != nil {
		return nil, err
	}
	return model.CloneReport(report), nil
}
