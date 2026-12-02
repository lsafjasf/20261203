package engine

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"logcluster/internal/analysis"
	"logcluster/internal/model"
)

type SplitResult struct {
	Merge  model.MergeRecord `json:"merge"`
	Groups []model.Group     `json:"groups"`
}

func (e *Engine) Merge(sourceGroupIDs []string, targetGroupID string) (model.MergeRecord, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	targetGroupID = strings.TrimSpace(targetGroupID)
	if targetGroupID == "" {
		return model.MergeRecord{}, fmt.Errorf("%w: target group is required", ErrInvalidInput)
	}
	sources := uniqueIDs(sourceGroupIDs)
	if len(sources) == 0 {
		return model.MergeRecord{}, fmt.Errorf("%w: at least one source group is required", ErrInvalidInput)
	}
	if containsID(sources, targetGroupID) {
		return model.MergeRecord{}, fmt.Errorf("%w: target cannot also be a source", ErrInvalidInput)
	}

	target, ok := e.effectiveGroups[targetGroupID]
	if !ok {
		return model.MergeRecord{}, fmt.Errorf("%w: target group %s", ErrNotFound, targetGroupID)
	}
	if target.Merged {
		return model.MergeRecord{}, fmt.Errorf("%w: target group is already merged", ErrConflict)
	}
	for _, sourceID := range sources {
		source, exists := e.effectiveGroups[sourceID]
		if !exists {
			return model.MergeRecord{}, fmt.Errorf("%w: source group %s", ErrNotFound, sourceID)
		}
		if source.Merged {
			return model.MergeRecord{}, fmt.Errorf("%w: source group %s is already merged", ErrConflict, sourceID)
		}
		if _, exists := e.baseGroups[sourceID]; !exists {
			return model.MergeRecord{}, fmt.Errorf("%w: source group %s is not a base group", ErrConflict, sourceID)
		}
	}
	if _, exists := e.baseGroups[targetGroupID]; !exists {
		return model.MergeRecord{}, fmt.Errorf("%w: target group %s is not a base group", ErrConflict, targetGroupID)
	}

	now := time.Now().UTC()
	merge := model.MergeRecord{
		ID:             analysis.StableID("mrg_", targetGroupID, strings.Join(sources, ","), now.Format(time.RFC3339Nano)),
		CreatedAt:      now,
		TargetGroupID:  targetGroupID,
		SourceGroupIDs: append([]string(nil), sources...),
		Status:         model.MergeActive,
		Before:         make([]model.GroupSnapshot, 0, len(sources)+1),
	}
	merge.Before = append(merge.Before, snapshotGroup(e.baseGroups[targetGroupID]))
	for _, sourceID := range sources {
		merge.Before = append(merge.Before, snapshotGroup(e.baseGroups[sourceID]))
	}

	backupEvents := append([]model.Event(nil), e.events...)
	backupFingerprints := append([]model.FingerprintRecord(nil), e.fingerprints...)
	backupMerges := append([]model.MergeRecord(nil), e.merges...)
	e.merges = append(e.merges, merge)
	e.rebuildLocked()
	if err := e.persistLocked(); err != nil {
		e.restoreLocked(backupEvents, backupFingerprints, backupMerges)
		return model.MergeRecord{}, err
	}
	return cloneMerge(merge), nil
}

func (e *Engine) Split(mergeID string) (SplitResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	mergeIndex := -1
	for index := range e.merges {
		if e.merges[index].ID == mergeID {
			mergeIndex = index
			break
		}
	}
	if mergeIndex < 0 {
		return SplitResult{}, fmt.Errorf("%w: merge %s", ErrNotFound, mergeID)
	}
	if e.merges[mergeIndex].Status != model.MergeActive {
		return SplitResult{}, fmt.Errorf("%w: merge %s is not active", ErrConflict, mergeID)
	}

	backupEvents := append([]model.Event(nil), e.events...)
	backupFingerprints := append([]model.FingerprintRecord(nil), e.fingerprints...)
	backupMerges := append([]model.MergeRecord(nil), e.merges...)
	now := time.Now().UTC()
	e.merges[mergeIndex].Status = model.MergeSplit
	e.merges[mergeIndex].SplitAt = &now
	e.rebuildLocked()
	if err := e.persistLocked(); err != nil {
		e.restoreLocked(backupEvents, backupFingerprints, backupMerges)
		return SplitResult{}, err
	}

	restored := make([]model.Group, 0, len(e.merges[mergeIndex].Before))
	for _, snapshot := range e.merges[mergeIndex].Before {
		if group, exists := e.effectiveGroups[snapshot.GroupID]; exists {
			restored = append(restored, *cloneGroup(group))
		}
	}
	sort.Slice(restored, func(i, j int) bool {
		if !restored[i].FirstSeen.Equal(restored[j].FirstSeen) {
			return restored[i].FirstSeen.Before(restored[j].FirstSeen)
		}
		return restored[i].ID < restored[j].ID
	})
	return SplitResult{
		Merge:  cloneMerge(e.merges[mergeIndex]),
		Groups: restored,
	}, nil
}

func snapshotGroup(group *model.Group) model.GroupSnapshot {
	fingerprints := make([]string, 0, len(group.Fingerprints))
	for _, record := range group.Fingerprints {
		fingerprints = append(fingerprints, record.Fingerprint)
	}
	return model.GroupSnapshot{
		GroupID:            group.ID,
		CanonicalKey:       group.CanonicalKey,
		PrimaryFingerprint: group.PrimaryFingerprint,
		Fingerprints:       fingerprints,
		ExceptionType:      group.ExceptionType,
		Source:             group.Source,
		Template:           group.Template,
		FirstSeen:          group.FirstSeen,
		LastSeen:           group.LastSeen,
		Count:              group.Count,
		EventIDs:           append([]string(nil), group.EventIDs...),
	}
}

func uniqueIDs(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func containsID(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
