package service

import (
	"fmt"
	"strings"

	"defectreview/internal/matching"
	"defectreview/internal/model"
)

type SupplementInput struct {
	Actor   string            `json:"actor"`
	From    string            `json:"from"`
	Subject string            `json:"subject"`
	Body    string            `json:"body"`
	Fields  map[string]string `json:"fields"`
}

type SupplementResult struct {
	Report        *model.Report    `json:"report"`
	SourceID      string           `json:"sourceId"`
	MergedFields  []string         `json:"mergedFields"`
	SkippedFields []string         `json:"skippedFields"`
	Conflicts     []model.Conflict `json:"conflicts"`
	IgnoredFields []string         `json:"ignoredFields,omitempty"`
}

// Supplement merges one reviewer's contribution into an existing report. The
// service lock serializes concurrent contributions: the first contribution can
// fill a blank field, while later differing values become visible conflicts.
func (s *Service) Supplement(reportID string, input SupplementInput) (*SupplementResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	report := s.findReportLocked(reportID)
	if report == nil {
		return nil, model.ErrNotFound
	}
	fields, ignored := NormalizeFields(input.Fields)
	if len(fields) == 0 && strings.TrimSpace(input.Body) == "" {
		return nil, fmt.Errorf("%w: provide at least one field or a body", model.ErrInvalid)
	}
	if input.Actor == "" {
		input.Actor = "supplementer"
	}
	sourceID := newID("src")
	now := s.now()
	report.Sources = append(report.Sources, model.Source{
		ID:         sourceID,
		Kind:       "supplement",
		From:       input.From,
		Subject:    input.Subject,
		Body:       input.Body,
		ReceivedAt: now,
		AddedAt:    now,
	})
	result := &SupplementResult{
		SourceID:      sourceID,
		MergedFields:  []string{},
		SkippedFields: []string{},
		Conflicts:     []model.Conflict{},
		IgnoredFields: ignored,
	}
	for _, name := range model.FieldOrder {
		value := fields[name]
		if value == "" {
			continue
		}
		merged, conflict := s.mergeFieldLocked(report, name, value, input.Actor, sourceID, "supplement")
		if merged {
			result.MergedFields = append(result.MergedFields, name)
		} else {
			result.SkippedFields = append(result.SkippedFields, name)
		}
		if conflict != nil {
			result.Conflicts = append(result.Conflicts, *conflict)
		}
	}
	for _, name := range result.MergedFields {
		if name == model.FieldTitle || name == model.FieldDescription {
			report.MatchKey, report.MatchBasis = matching.Key(report.FieldValue(model.FieldTitle), report.FieldValue(model.FieldDescription))
			break
		}
	}
	s.enrichLocked(report, false)
	if err := s.commitLocked(report, "supplement", input.Actor); err != nil {
		return nil, err
	}
	result.Report = model.CloneReport(report)
	return result, nil
}

type ConflictResolutionInput struct {
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Value  string `json:"value,omitempty"`
	Lock   bool   `json:"lock,omitempty"`
}

func (s *Service) ResolveConflict(reportID, conflictID string, input ConflictResolutionInput) (*model.Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	report := s.findReportLocked(reportID)
	if report == nil {
		return nil, model.ErrNotFound
	}
	if input.Actor == "" {
		input.Actor = "reviewer"
	}
	action := strings.ToLower(strings.TrimSpace(input.Action))
	if action != "keep" && action != "use_incoming" && action != "manual" {
		return nil, fmt.Errorf("%w: action must be keep, use_incoming or manual", model.ErrInvalid)
	}
	var conflict *model.Conflict
	for i := range report.Conflicts {
		if report.Conflicts[i].ID == conflictID {
			conflict = &report.Conflicts[i]
			break
		}
	}
	if conflict == nil {
		return nil, model.ErrNotFound
	}
	if conflict.Status != model.ConflictOpen {
		return nil, fmt.Errorf("%w: conflict already resolved", model.ErrConflict)
	}
	field := report.Fields[conflict.Field]
	if field == nil {
		field = &model.FieldState{}
		report.Fields[conflict.Field] = field
	}
	now := s.now()
	switch action {
	case "use_incoming":
		field.Value = conflict.IncomingValue
		field.Source = conflict.IncomingSource
		field.SourceID = conflict.IncomingSourceID
		field.Confirmed = true
		field.UpdatedAt = now
		if input.Lock {
			field.Locked = true
		}
		if field.Suggestion != nil {
			field.Suggestion.Status = model.SuggestionSuperseded
		}
		conflict.Resolution = "used_incoming"
	case "manual":
		value := strings.TrimSpace(input.Value)
		if value == "" {
			return nil, fmt.Errorf("%w: manual resolution requires a value", model.ErrInvalid)
		}
		field.Value = value
		field.Source = "manual:" + input.Actor
		field.SourceID = ""
		field.Confirmed = true
		field.UpdatedAt = now
		if input.Lock {
			field.Locked = true
		}
		if field.Suggestion != nil {
			field.Suggestion.Status = model.SuggestionSuperseded
		}
		conflict.Resolution = "manual"
	case "keep":
		conflict.Resolution = "kept_existing"
	}
	conflict.Status = model.ConflictResolved
	conflict.ResolvedBy = input.Actor
	conflict.ResolvedAt = &now
	if (conflict.Field == model.FieldTitle || conflict.Field == model.FieldDescription) && action != "keep" {
		report.MatchKey, report.MatchBasis = matching.Key(report.FieldValue(model.FieldTitle), report.FieldValue(model.FieldDescription))
	}
	if err := s.commitLocked(report, "resolve_conflict:"+conflict.Field+"="+action, input.Actor); err != nil {
		return nil, err
	}
	return model.CloneReport(report), nil
}
