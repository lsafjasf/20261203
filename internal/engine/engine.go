package engine

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"logcluster/internal/analysis"
	"logcluster/internal/model"
	"logcluster/internal/store"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflicting operation")
	ErrInvalidInput = errors.New("invalid input")
)

type ValidationError struct {
	Index   int
	Message string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("input %d: %s", e.Index, e.Message)
}

func (e *ValidationError) Unwrap() error {
	return ErrInvalidInput
}

type Engine struct {
	mu sync.RWMutex

	storage *store.Store

	events       []model.Event
	fingerprints []model.FingerprintRecord
	merges       []model.MergeRecord

	dedupeIndex     map[string]int
	baseGroups      map[string]*model.Group
	effectiveGroups map[string]*model.Group
	eventGroupIndex map[string][]model.Event
}

func New(dataDir string) (*Engine, error) {
	storage, err := store.Open(dataDir)
	if err != nil {
		return nil, err
	}
	engine := &Engine{storage: storage}
	snapshot, err := storage.Load()
	if err != nil {
		return nil, err
	}
	engine.events = snapshot.Events
	engine.fingerprints = snapshot.Fingerprints
	engine.merges = snapshot.Merges
	engine.normalizeLoaded()
	engine.rebuildLocked()
	if err := engine.persistLocked(); err != nil {
		return nil, err
	}
	return engine, nil
}

func (e *Engine) DataDir() string {
	return e.storage.Dir()
}

func (e *Engine) normalizeLoaded() {
	seen := make(map[string]bool, len(e.events))
	events := make([]model.Event, 0, len(e.events))
	for index := range e.events {
		event := e.events[index]
		event.ExceptionType = analysis.Clean(event.ExceptionType)
		event.Source = analysis.Clean(event.Source)
		event.Template = analysis.Clean(event.Template)
		if event.Template == "" {
			event.Template = analysis.DeriveTemplate(event.Message)
		}
		event.CanonicalKey = analysis.CanonicalKey(event.ExceptionType, event.Source, event.Template)
		event.Fingerprint = analysis.Fingerprint(event.Fingerprint, event.CanonicalKey, event.StackTrace)
		if event.GroupID == "" {
			event.GroupID = analysis.GroupID(event.CanonicalKey)
		}
		if event.DedupeKey == "" {
			event.DedupeKey = analysis.DedupeKey("", event.Timestamp.UTC().Format(time.RFC3339Nano),
				event.ExceptionType, event.Source, event.Template, event.Message, event.StackTrace)
		}
		if event.ID == "" {
			event.ID = analysis.StableID("evt_", event.DedupeKey)
		}
		if event.ExternalID == "" && strings.HasPrefix(event.DedupeKey, "key:") {
			event.ExternalID = strings.TrimPrefix(event.DedupeKey, "key:")
		}
		if event.ReceivedAt.IsZero() {
			event.ReceivedAt = event.Timestamp
		}
		if event.Timestamp.IsZero() {
			event.Timestamp = event.ReceivedAt
		}
		if event.Level == "" {
			event.Level = "error"
		}
		if event.Arrival == "" {
			event.Arrival = model.ArrivalKnownIssue
		}
		if seen[event.DedupeKey] {
			continue
		}
		seen[event.DedupeKey] = true
		events = append(events, event)
	}
	e.events = events
	for index := range e.merges {
		if e.merges[index].Status == "" {
			if e.merges[index].SplitAt != nil {
				e.merges[index].Status = model.MergeSplit
			} else {
				e.merges[index].Status = model.MergeActive
			}
		}
	}
}

func (e *Engine) Ingest(inputs []model.IngestInput) (model.IngestBatchResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if len(inputs) == 0 {
		return model.IngestBatchResult{Results: []model.IngestResult{}}, nil
	}

	backupEvents := append([]model.Event(nil), e.events...)
	backupFingerprints := append([]model.FingerprintRecord(nil), e.fingerprints...)
	backupMerges := append([]model.MergeRecord(nil), e.merges...)
	now := time.Now().UTC()
	result := model.IngestBatchResult{Results: make([]model.IngestResult, 0, len(inputs))}

	index := e.newIngestIndex()
	for inputIndex, input := range inputs {
		event, rawKey, err := normalizeInput(input, now, inputIndex)
		if err != nil {
			e.restoreLocked(backupEvents, backupFingerprints, backupMerges)
			return model.IngestBatchResult{}, err
		}

		if existingIndex, duplicate := e.dedupeIndex[rawKey]; duplicate {
			existing := e.events[existingIndex]
			result.Duplicates++
			result.Results = append(result.Results, model.IngestResult{
				Index:       inputIndex,
				EventID:     displayEventID(existing),
				Duplicate:   true,
				Arrival:     model.ArrivalDuplicate,
				GroupID:     existing.GroupID,
				Fingerprint: existing.Fingerprint,
				Template:    existing.Template,
				Message:     existing.Message,
			})
			continue
		}

		groupID := index.resolve(event)
		event.GroupID = groupID
		wasKnown := index.knownGroup[groupID]
		fingerprintKnown := index.fingerprints[groupID][event.Fingerprint]
		previousFingerprint := index.primaryFingerprint[groupID]
		switch {
		case !wasKnown:
			event.Arrival = model.ArrivalNewIssue
		case !fingerprintKnown:
			event.Arrival = model.ArrivalFingerprintChange
		default:
			event.Arrival = model.ArrivalKnownIssue
		}
		index.accept(event, groupID)
		e.events = append(e.events, event)
		e.dedupeIndex[rawKey] = len(e.events) - 1
		result.Accepted++
		result.Results = append(result.Results, model.IngestResult{
			Index:               inputIndex,
			EventID:             displayEventID(event),
			Arrival:             event.Arrival,
			GroupID:             groupID,
			Fingerprint:         event.Fingerprint,
			PreviousFingerprint: previousFingerprint,
			Template:            event.Template,
			Message:             event.Message,
		})
	}

	e.rebuildLocked()
	if err := e.persistLocked(); err != nil {
		e.restoreLocked(backupEvents, backupFingerprints, backupMerges)
		return model.IngestBatchResult{}, err
	}
	return result, nil
}

func normalizeInput(input model.IngestInput, now time.Time, index int) (model.Event, string, error) {
	exceptionType := analysis.Clean(input.ExceptionType)
	source := analysis.Clean(input.Source)
	if exceptionType == "" {
		return model.Event{}, "", &ValidationError{Index: index, Message: "exception_type is required"}
	}
	if source == "" {
		return model.Event{}, "", &ValidationError{Index: index, Message: "source is required"}
	}
	if strings.TrimSpace(input.Message) == "" && strings.TrimSpace(input.StackTrace) == "" {
		return model.Event{}, "", &ValidationError{Index: index, Message: "message or stack_trace is required"}
	}

	message := strings.TrimSpace(input.Message)
	stack := strings.TrimSpace(input.StackTrace)
	template := analysis.Clean(input.Template)
	if template == "" {
		template = analysis.DeriveTemplate(message)
	}
	canonicalKey := analysis.CanonicalKey(exceptionType, source, template)
	fingerprint := analysis.Fingerprint(input.Fingerprint, canonicalKey, stack)

	receivedAt := input.ReceivedAt.UTC()
	if receivedAt.IsZero() {
		receivedAt = now
	}
	timestamp := input.Timestamp.UTC()
	if timestamp.IsZero() {
		timestamp = receivedAt
	}

	explicitDedupe := input.EventID
	if explicitDedupe == "" {
		explicitDedupe = input.ID
	}
	if explicitDedupe == "" {
		explicitDedupe = input.DedupeKey
	}
	if explicitDedupe == "" {
		explicitDedupe = input.RetryID
	}
	explicitDedupe = analysis.Clean(explicitDedupe)
	dedupeKey := analysis.DedupeKey(explicitDedupe, timestamp.Format(time.RFC3339Nano),
		exceptionType, source, template, message, stack)

	return model.Event{
		ID:            analysis.StableID("evt_", dedupeKey),
		ExternalID:    explicitDedupe,
		DedupeKey:     dedupeKey,
		Timestamp:     timestamp,
		ReceivedAt:    receivedAt,
		Level:         analysis.NormalizeLevel(input.Level),
		ExceptionType: exceptionType,
		Source:        source,
		Message:       message,
		StackTrace:    stack,
		Template:      template,
		Fingerprint:   fingerprint,
		CanonicalKey:  canonicalKey,
		Metadata:      input.Metadata,
	}, dedupeKey, nil
}

func displayEventID(event model.Event) string {
	if event.ExternalID != "" {
		return event.ExternalID
	}
	return event.ID
}

func (e *Engine) persistLocked() error {
	return e.storage.Save(store.Snapshot{
		Events:       append([]model.Event(nil), e.events...),
		Fingerprints: append([]model.FingerprintRecord(nil), e.fingerprints...),
		Merges:       append([]model.MergeRecord(nil), e.merges...),
	})
}

func (e *Engine) restoreLocked(events []model.Event, fingerprints []model.FingerprintRecord, merges []model.MergeRecord) {
	e.events = events
	e.fingerprints = fingerprints
	e.merges = merges
	e.rebuildLocked()
}
