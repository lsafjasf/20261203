package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

type Service struct {
	store   *Store
	cleaner *Cleaner
	now     func() time.Time
	newID   func(string) string
}

func NewService(store *Store, cleaner *Cleaner) *Service {
	return &Service{
		store:   store,
		cleaner: cleaner,
		now:     func() time.Time { return time.Now().UTC() },
		newID:   DefaultID,
	}
}

func DefaultID(prefix string) string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return prefix + "_" + strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return prefix + "_" + hex.EncodeToString(buffer)
}

func (s *Service) Ingest(input FeedbackInput) (*IngestResult, error) {
	if err := ValidateFeedbackInput(input); err != nil {
		if validation, ok := err.(*ValidationError); ok {
			if _, sourceErr := NormalizeSource(input.Source); sourceErr != nil {
				_ = s.recordInvalidSource(input.Source)
			}
			_ = validation
		}
		return nil, err
	}

	source, _ := NormalizeSource(input.Source)
	action := FeedbackAction(strings.ToLower(strings.TrimSpace(input.Action)))
	now := s.now()
	cleaned := s.cleaner.CleanFeedback(input)
	reference := cleaned.Answer
	if action == ActionModified {
		reference = cleaned.RevisedAnswer
	}
	contentHash, dedupKey := ContentFingerprint(action, cleaned.Prompt, reference)

	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	if strings.TrimSpace(input.EventID) != "" {
		for i := range s.store.Samples {
			if s.store.Samples[i].EventID == input.EventID {
				return s.duplicateResultLocked(s.store.Samples[i], "event_id", now)
			}
		}
	}
	for i := range s.store.Samples {
		if s.store.Samples[i].DedupKey == dedupKey {
			return s.duplicateResultLocked(s.store.Samples[i], "content_fingerprint", now)
		}
	}

	sample := FeedbackSample{
		ID:               s.newID("fb"),
		EventID:          strings.TrimSpace(input.EventID),
		Source:           source,
		SourceRef:        cleaned.SourceRef,
		Action:           action,
		Prompt:           cleaned.Prompt,
		Answer:           cleaned.Answer,
		RevisedAnswer:    cleaned.RevisedAnswer,
		Comment:          cleaned.Comment,
		SubjectPseudonym: cleaned.SubjectPseudonym,
		PrivacyVersion:   PrivacyVersion,
		Redactions:       cleaned.Redactions,
		DedupKey:         dedupKey,
		ContentHash:      contentHash,
		Status:           StatusPending,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	s.store.Samples = append(s.store.Samples, sample)

	stats := s.sourceStatsLocked(source)
	stats.Incoming++
	stats.Accepted++
	stats.Pending++
	switch action {
	case ActionAccepted:
		stats.ByAction.Accepted++
	case ActionModified:
		stats.ByAction.Modified++
	case ActionRejected:
		stats.ByAction.Rejected++
	}
	s.store.Distribution.Sources[source] = stats
	s.store.Distribution.TotalIncoming++
	s.store.Distribution.TotalAccepted++
	s.store.Distribution.UpdatedAt = now

	s.rebuildSnapshotLocked(now)
	if err := s.store.PersistAll(); err != nil {
		return nil, err
	}
	return &IngestResult{Sample: &sample}, nil
}

func (s *Service) duplicateResultLocked(existing FeedbackSample, reason string, now time.Time) (*IngestResult, error) {
	stats := s.sourceStatsLocked(existing.Source)
	stats.Duplicates++
	s.store.Distribution.Sources[existing.Source] = stats
	s.store.Distribution.TotalDuplicates++
	s.store.Distribution.UpdatedAt = now
	if err := s.store.PersistAll(); err != nil {
		return nil, err
	}
	existingCopy := existing
	return &IngestResult{
		Duplicate:  true,
		Reason:     reason,
		ExistingID: existing.ID,
		Sample:     &existingCopy,
	}, nil
}

func (s *Service) recordInvalidSource(rawSource string) error {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(rawSource))
	if key == "" {
		key = "unknown"
	}
	if len(key) > 80 {
		key = key[:80]
	}
	stats := s.sourceStatsLocked(key)
	stats.Source = key
	stats.Incoming++
	stats.InvalidSource++
	s.store.Distribution.Sources[key] = stats
	s.store.Distribution.TotalIncoming++
	s.store.Distribution.TotalInvalidSource++
	s.store.Distribution.UpdatedAt = s.now()
	return s.store.PersistAll()
}

func (s *Service) sourceStatsLocked(source string) SourceStats {
	stats := s.store.Distribution.Sources[source]
	stats.Source = source
	if stats.ByAction == (SourceActionStats{}) {
		stats.ByAction = SourceActionStats{}
	}
	return stats
}

func (s *Service) ListSamples(status, source, query string) []FeedbackSample {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	status = strings.ToLower(strings.TrimSpace(status))
	source = strings.ToLower(strings.TrimSpace(source))
	query = strings.ToLower(strings.TrimSpace(query))
	result := make([]FeedbackSample, 0, len(s.store.Samples))
	for _, sample := range s.store.Samples {
		if status != "" && status != "all" && string(sample.Status) != status {
			continue
		}
		if source != "" && source != "all" && sample.Source != source {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(sample.Prompt), query) &&
			!strings.Contains(strings.ToLower(sample.Answer), query) &&
			!strings.Contains(strings.ToLower(sample.RevisedAnswer), query) &&
			!strings.Contains(strings.ToLower(sample.ID), query) {
			continue
		}
		result = append(result, sample)
	}
	sortSamples(result)
	return result
}

func (s *Service) GetSample(id string) (*FeedbackSample, error) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	for i := range s.store.Samples {
		if s.store.Samples[i].ID == id {
			sample := s.store.Samples[i]
			return &sample, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Service) ListWithdrawals() []Withdrawal {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	result := make([]Withdrawal, len(s.store.Withdrawals))
	copy(result, s.store.Withdrawals)
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result
}

func (s *Service) Distribution() SourceDistribution {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	distribution := s.store.Distribution
	sources := make(map[string]SourceStats, len(distribution.Sources))
	for key, value := range distribution.Sources {
		sources[key] = value
	}
	distribution.Sources = sources
	return distribution
}

func (s *Service) Snapshot() EvaluationSnapshot {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	return s.store.Snapshot
}

func IsNotFound(err error) bool {
	return errors.Is(err, ErrNotFound)
}
