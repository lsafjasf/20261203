package main

import (
	"fmt"
	"sort"
	"time"
)

func (s *Service) rebuildSnapshotLocked(now time.Time) {
	version := s.store.Snapshot.Version + 1
	snapshot := EvaluationSnapshot{
		SchemaVersion:  SnapshotSchema,
		SnapshotID:     fmt.Sprintf("snap-v%d", version),
		Version:        version,
		GeneratedAt:    now,
		Samples:        make([]SnapshotSample, 0),
		InvalidatedIDs: make([]string, 0),
	}

	invalidated := make(map[string]struct{})
	for _, record := range s.store.Withdrawals {
		invalidated[record.SampleID] = struct{}{}
	}

	for _, sample := range s.store.Samples {
		if sample.Status == StatusWithdrawn {
			invalidated[sample.ID] = struct{}{}
			continue
		}
		if sample.Status == StatusRejected {
			continue
		}
		reference := sample.Answer
		if sample.Action == ActionModified {
			reference = sample.RevisedAnswer
		}
		snapshot.Samples = append(snapshot.Samples, SnapshotSample{
			ID:              sample.ID,
			Source:          sample.Source,
			Action:          sample.Action,
			Status:          sample.Status,
			Prompt:          sample.Prompt,
			Answer:          sample.Answer,
			ReferenceAnswer: reference,
			ContentHash:     sample.ContentHash,
		})
	}

	for id := range invalidated {
		snapshot.InvalidatedIDs = append(snapshot.InvalidatedIDs, id)
	}
	sort.Strings(snapshot.InvalidatedIDs)
	s.store.Snapshot = snapshot
}
