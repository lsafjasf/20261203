package main

import (
	"errors"
	"strings"
)

var ErrConflict = errors.New("sample state conflict")

type ConflictError struct {
	Message string
}

func (e *ConflictError) Error() string {
	return e.Message
}

func (s *Service) Review(id string, request ReviewRequest) (*FeedbackSample, error) {
	decision := strings.ToLower(strings.TrimSpace(request.Decision))
	reviewer := strings.TrimSpace(request.Reviewer)
	note := strings.TrimSpace(request.Note)
	var issues []string
	if decision != "approve" && decision != "reject" {
		issues = append(issues, "decision must be approve or reject")
	}
	if reviewer == "" {
		issues = append(issues, "reviewer is required")
	}
	if len([]rune(reviewer)) > 80 {
		issues = append(issues, "reviewer is too long")
	}
	if len([]rune(note)) > 1000 {
		issues = append(issues, "review note is too long")
	}
	if len(issues) > 0 {
		return nil, &ValidationError{Issues: issues}
	}

	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	index := -1
	for i := range s.store.Samples {
		if s.store.Samples[i].ID == id {
			index = i
			break
		}
	}
	if index == -1 {
		return nil, ErrNotFound
	}
	sample := s.store.Samples[index]
	if sample.Status != StatusPending {
		return nil, &ConflictError{Message: "only pending samples can be reviewed; current status is " + string(sample.Status)}
	}

	now := s.now()
	sample.ReviewedBy = reviewer
	sample.ReviewedAt = &now
	sample.ReviewNote = note
	sample.UpdatedAt = now
	if decision == "approve" {
		sample.Status = StatusApproved
		sample.PromotedAt = &now
	} else {
		sample.Status = StatusRejected
	}

	stats := s.sourceStatsLocked(sample.Source)
	stats.Pending--
	if decision == "approve" {
		stats.Approved++
	} else {
		stats.ReviewRejected++
	}
	s.store.Distribution.Sources[sample.Source] = stats
	s.store.Distribution.UpdatedAt = now
	s.store.Samples[index] = sample
	s.rebuildSnapshotLocked(now)
	if err := s.store.PersistAll(); err != nil {
		return nil, err
	}
	return &sample, nil
}

func (s *Service) Withdraw(id string, request WithdrawRequest) (*Withdrawal, *FeedbackSample, error) {
	reason := strings.TrimSpace(request.Reason)
	operator := strings.TrimSpace(request.WithdrawnBy)
	var issues []string
	if reason == "" {
		issues = append(issues, "withdrawal reason is required")
	}
	if operator == "" {
		issues = append(issues, "withdrawn_by is required")
	}
	if len([]rune(reason)) > 1000 {
		issues = append(issues, "withdrawal reason is too long")
	}
	if len([]rune(operator)) > 80 {
		issues = append(issues, "withdrawn_by is too long")
	}
	if len(issues) > 0 {
		return nil, nil, &ValidationError{Issues: issues}
	}

	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	index := -1
	for i := range s.store.Samples {
		if s.store.Samples[i].ID == id {
			index = i
			break
		}
	}
	if index == -1 {
		return nil, nil, ErrNotFound
	}
	sample := s.store.Samples[index]
	if sample.Status == StatusWithdrawn && sample.Withdrawal != nil {
		record := *sample.Withdrawal
		return &record, &sample, nil
	}

	now := s.now()
	record := Withdrawal{
		ID:                  s.newID("wd"),
		SampleID:            sample.ID,
		EventID:             sample.EventID,
		Source:              sample.Source,
		Reason:              reason,
		WithdrawnBy:         operator,
		WithdrawnAt:         now,
		SnapshotInvalidated: true,
	}
	previousStatus := sample.Status
	sample.Status = StatusWithdrawn
	sample.Withdrawal = &record
	sample.UpdatedAt = now
	s.store.Samples[index] = sample
	s.store.Withdrawals = append(s.store.Withdrawals, record)

	stats := s.sourceStatsLocked(sample.Source)
	switch previousStatus {
	case StatusPending:
		stats.Pending--
	case StatusApproved:
		stats.Approved--
	case StatusRejected:
		stats.ReviewRejected--
	}
	stats.Withdrawn++
	s.store.Distribution.Sources[sample.Source] = stats
	s.store.Distribution.UpdatedAt = now
	s.rebuildSnapshotLocked(now)
	if err := s.store.PersistAll(); err != nil {
		return nil, nil, err
	}
	return &record, &sample, nil
}

func IsConflict(err error) bool {
	var conflict *ConflictError
	return errors.As(err, &conflict) || errors.Is(err, ErrConflict)
}
