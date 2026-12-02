package service

import (
	"fmt"

	"defectreview/internal/matching"
	"defectreview/internal/model"
)

type WithdrawInput struct {
	Actor  string `json:"actor"`
	Reason string `json:"reason"`
}

func (s *Service) WithdrawSource(reportID, sourceID string, input WithdrawInput) (*model.Withdrawal, *model.Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	report := s.findReportLocked(reportID)
	if report == nil {
		return nil, nil, model.ErrNotFound
	}
	sourceIndex := -1
	for i := range report.Sources {
		if report.Sources[i].ID == sourceID {
			sourceIndex = i
			break
		}
	}
	if sourceIndex < 0 {
		return nil, nil, model.ErrNotFound
	}
	if report.Sources[sourceIndex].Withdrawn {
		return nil, nil, fmt.Errorf("%w: source already withdrawn", model.ErrConflict)
	}
	if input.Actor == "" {
		input.Actor = "reviewer"
	}
	now := s.now()
	source := &report.Sources[sourceIndex]
	source.Withdrawn = true
	source.WithdrawnAt = &now
	source.WithdrawalReason = input.Reason
	withdrawal := model.Withdrawal{
		ID:            newID("wdr"),
		ReportID:      reportID,
		SourceID:      sourceID,
		SourceSubject: source.Subject,
		Actor:         input.Actor,
		Reason:        input.Reason,
		CreatedAt:     now,
	}
	cleared := make(map[string]bool)
	for _, name := range model.FieldOrder {
		field := report.Fields[name]
		if field == nil || field.SourceID != sourceID || field.Value == "" {
			continue
		}
		if field.Locked {
			withdrawal.ProtectedFields = append(withdrawal.ProtectedFields, name)
			continue
		}
		field.Value = ""
		field.Source = ""
		field.SourceID = ""
		field.Confirmed = false
		field.UpdatedAt = now
		field.Suggestion = nil
		withdrawal.ClearedFields = append(withdrawal.ClearedFields, name)
		cleared[name] = true
	}
	for i := range report.Conflicts {
		conflict := &report.Conflicts[i]
		if conflict.Status != model.ConflictOpen {
			continue
		}
		if conflict.IncomingSourceID == sourceID {
			conflict.Status = model.ConflictResolved
			conflict.Resolution = "source_withdrawn"
			conflict.ResolvedBy = input.Actor
			conflict.ResolvedAt = &now
			continue
		}
		if cleared[conflict.Field] {
			conflict.ExistingValue = ""
			conflict.ExistingSource = ""
			if conflict.Note != "" {
				conflict.Note += " "
			}
			conflict.Note += "现有来源已撤回，字段当前为空。"
		}
	}
	if cleared[model.FieldTitle] || cleared[model.FieldDescription] {
		report.MatchKey, report.MatchBasis = matching.Key(report.FieldValue(model.FieldTitle), report.FieldValue(model.FieldDescription))
	}
	s.data.Withdrawals = append(s.data.Withdrawals, withdrawal)
	s.enrichLocked(report, false)
	if err := s.commitLocked(report, "source_withdrawn", input.Actor); err != nil {
		return nil, nil, err
	}
	return &withdrawal, model.CloneReport(report), nil
}
