package engine

import (
	"sort"

	"logcluster/internal/model"
)

func (e *Engine) Groups() []model.Group {
	e.mu.RLock()
	defer e.mu.RUnlock()
	groups := make([]model.Group, 0, len(e.effectiveGroups))
	for _, group := range e.effectiveGroups {
		groups = append(groups, *cloneGroup(group))
	}
	sort.Slice(groups, func(i, j int) bool {
		if !groups[i].LastSeen.Equal(groups[j].LastSeen) {
			return groups[i].LastSeen.After(groups[j].LastSeen)
		}
		if groups[i].Count != groups[j].Count {
			return groups[i].Count > groups[j].Count
		}
		return groups[i].ID < groups[j].ID
	})
	return groups
}

func (e *Engine) Group(groupID string) (model.Group, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	group, ok := e.effectiveGroups[groupID]
	if !ok {
		return model.Group{}, ErrNotFound
	}
	return *cloneGroup(group), nil
}

func (e *Engine) EventsForGroup(groupID string, limit int) ([]model.Event, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	group, ok := e.effectiveGroups[groupID]
	if !ok {
		return nil, ErrNotFound
	}
	events := make([]model.Event, 0, len(group.EventIDs))
	allowed := make(map[string]bool, len(group.EventIDs))
	for _, id := range group.EventIDs {
		allowed[id] = true
	}
	for _, event := range e.events {
		if allowed[event.ID] {
			events = append(events, event)
		}
	}
	sort.SliceStable(events, func(i, j int) bool {
		if !events[i].ReceivedAt.Equal(events[j].ReceivedAt) {
			return events[i].ReceivedAt.After(events[j].ReceivedAt)
		}
		return events[i].Timestamp.After(events[j].Timestamp)
	})
	if limit > 0 && len(events) > limit {
		events = events[:limit]
	}
	return events, nil
}

func (e *Engine) Stats() model.Stats {
	e.mu.RLock()
	defer e.mu.RUnlock()
	stats := model.Stats{
		Events:       len(e.events),
		Groups:       len(e.effectiveGroups),
		BaseGroups:   len(e.baseGroups),
		Fingerprints: len(e.fingerprints),
	}
	for _, group := range e.effectiveGroups {
		if group.Merged {
			stats.MergedGroups++
		}
	}
	for _, merge := range e.merges {
		if merge.Status == model.MergeActive {
			stats.ActiveMerges++
		}
	}
	return stats
}

func (e *Engine) Buckets() []model.Bucket {
	e.mu.RLock()
	defer e.mu.RUnlock()
	type key struct {
		exceptionType string
		source        string
	}
	buckets := make(map[key]model.Bucket)
	for _, group := range e.effectiveGroups {
		k := key{exceptionType: group.ExceptionType, source: group.Source}
		bucket := buckets[k]
		bucket.ExceptionType = group.ExceptionType
		bucket.Source = group.Source
		bucket.Groups++
		bucket.Events += group.Count
		buckets[k] = bucket
	}
	result := make([]model.Bucket, 0, len(buckets))
	for _, bucket := range buckets {
		result = append(result, bucket)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Events != result[j].Events {
			return result[i].Events > result[j].Events
		}
		if result[i].ExceptionType != result[j].ExceptionType {
			return result[i].ExceptionType < result[j].ExceptionType
		}
		return result[i].Source < result[j].Source
	})
	return result
}

func (e *Engine) Fingerprints() []model.FingerprintRecord {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return append([]model.FingerprintRecord(nil), e.fingerprints...)
}

func (e *Engine) Merges() []model.MergeRecord {
	e.mu.RLock()
	defer e.mu.RUnlock()
	merges := make([]model.MergeRecord, len(e.merges))
	for index := range e.merges {
		merges[index] = cloneMerge(e.merges[index])
	}
	sort.Slice(merges, func(i, j int) bool {
		return merges[i].CreatedAt.After(merges[j].CreatedAt)
	})
	return merges
}

func cloneMerge(merge model.MergeRecord) model.MergeRecord {
	clone := merge
	clone.SourceGroupIDs = append([]string(nil), merge.SourceGroupIDs...)
	clone.Before = append([]model.GroupSnapshot(nil), merge.Before...)
	for index := range clone.Before {
		clone.Before[index].Fingerprints = append([]string(nil), clone.Before[index].Fingerprints...)
		clone.Before[index].EventIDs = append([]string(nil), clone.Before[index].EventIDs...)
	}
	if merge.SplitAt != nil {
		splitAt := *merge.SplitAt
		clone.SplitAt = &splitAt
	}
	return clone
}
