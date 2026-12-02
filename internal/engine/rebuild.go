package engine

import (
	"sort"
	"strings"

	"logcluster/internal/analysis"
	"logcluster/internal/model"
)

type ingestIndex struct {
	knownGroup         map[string]bool
	canonical          map[string]string
	fingerprints       map[string]map[string]bool
	primaryFingerprint map[string]string
	scopeFingerprint   map[string]string
	groupScope         map[string]string
}

func (e *Engine) newIngestIndex() *ingestIndex {
	index := &ingestIndex{
		knownGroup:         make(map[string]bool),
		canonical:          make(map[string]string),
		fingerprints:       make(map[string]map[string]bool),
		primaryFingerprint: make(map[string]string),
		scopeFingerprint:   make(map[string]string),
		groupScope:         make(map[string]string),
	}
	for groupID, group := range e.baseGroups {
		index.knownGroup[groupID] = true
		index.canonical[group.CanonicalKey] = groupID
		index.primaryFingerprint[groupID] = group.PrimaryFingerprint
		index.groupScope[groupID] = scopeKey(group.ExceptionType, group.Source)
		index.fingerprints[groupID] = make(map[string]bool)
		for _, event := range e.eventGroupIndex[groupID] {
			index.canonical[event.CanonicalKey] = groupID
			index.fingerprints[groupID][event.Fingerprint] = true
			index.scopeFingerprint[scopeKey(event.ExceptionType, event.Source)+"\x1f"+event.Fingerprint] = groupID
		}
		for _, record := range group.Fingerprints {
			index.fingerprints[groupID][record.Fingerprint] = true
			index.scopeFingerprint[scopeKey(group.ExceptionType, group.Source)+"\x1f"+record.Fingerprint] = groupID
		}
	}
	return index
}

func (index *ingestIndex) resolve(event model.Event) string {
	if groupID, ok := index.canonical[event.CanonicalKey]; ok {
		return groupID
	}
	key := scopeKey(event.ExceptionType, event.Source) + "\x1f" + event.Fingerprint
	if groupID, ok := index.scopeFingerprint[key]; ok {
		return groupID
	}
	return analysis.GroupID(event.CanonicalKey)
}

func (index *ingestIndex) accept(event model.Event, groupID string) {
	index.knownGroup[groupID] = true
	index.canonical[event.CanonicalKey] = groupID
	if index.fingerprints[groupID] == nil {
		index.fingerprints[groupID] = make(map[string]bool)
	}
	index.fingerprints[groupID][event.Fingerprint] = true
	index.primaryFingerprint[groupID] = event.Fingerprint
	index.groupScope[groupID] = scopeKey(event.ExceptionType, event.Source)
	index.scopeFingerprint[index.groupScope[groupID]+"\x1f"+event.Fingerprint] = groupID
}

func scopeKey(exceptionType, source string) string {
	return strings.ToLower(analysis.Clean(exceptionType)) + "\x1f" + strings.ToLower(analysis.Clean(source))
}

func (e *Engine) rebuildLocked() {
	e.dedupeIndex = make(map[string]int, len(e.events))
	for index, event := range e.events {
		e.dedupeIndex[event.DedupeKey] = index
	}

	e.fingerprints = deriveFingerprints(e.events, e.fingerprints)
	eventsByGroup := make(map[string][]model.Event)
	for _, event := range e.events {
		eventsByGroup[event.GroupID] = append(eventsByGroup[event.GroupID], event)
	}
	e.eventGroupIndex = eventsByGroup

	e.baseGroups = make(map[string]*model.Group, len(eventsByGroup))
	for groupID, events := range eventsByGroup {
		records := fingerprintsForGroups(e.fingerprints, []string{groupID})
		e.baseGroups[groupID] = buildGroup(groupID, events, records, groupMetadata{})
	}
	e.effectiveGroups = e.buildEffectiveGroups()
}

type groupMetadata struct {
	mergeID           string
	mergedFrom        []string
	identityCanonical string
	identityException string
	identitySource    string
	identityTemplate  string
}

func (e *Engine) buildEffectiveGroups() map[string]*model.Group {
	effective := make(map[string]*model.Group, len(e.baseGroups))
	usedSources := make(map[string]bool)
	mergeByTarget := make(map[string]model.MergeRecord)
	for _, merge := range e.merges {
		if merge.Status != model.MergeActive {
			continue
		}
		if _, ok := e.baseGroups[merge.TargetGroupID]; !ok {
			continue
		}
		valid := true
		for _, sourceID := range merge.SourceGroupIDs {
			if _, ok := e.baseGroups[sourceID]; !ok {
				valid = false
				break
			}
		}
		if !valid {
			continue
		}
		mergeByTarget[merge.TargetGroupID] = merge
		for _, sourceID := range merge.SourceGroupIDs {
			usedSources[sourceID] = true
		}
	}

	for groupID, base := range e.baseGroups {
		if usedSources[groupID] {
			continue
		}
		merge, merged := mergeByTarget[groupID]
		if !merged {
			effective[groupID] = cloneGroup(base)
			continue
		}
		ids := []string{groupID}
		ids = append(ids, merge.SourceGroupIDs...)
		events := make([]model.Event, 0, base.Count)
		for _, id := range ids {
			events = append(events, e.eventGroupIndex[id]...)
		}
		records := fingerprintsForGroups(e.fingerprints, ids)
		effective[groupID] = buildGroup(groupID, events, records, groupMetadata{
			mergeID:           merge.ID,
			mergedFrom:        append([]string(nil), merge.SourceGroupIDs...),
			identityCanonical: base.CanonicalKey,
			identityException: base.ExceptionType,
			identitySource:    base.Source,
			identityTemplate:  base.Template,
		})
	}
	return effective
}

func deriveFingerprints(events []model.Event, previous []model.FingerprintRecord) []model.FingerprintRecord {
	type aggregate struct {
		record model.FingerprintRecord
	}
	records := make(map[string]*aggregate)
	latestByGroup := make(map[string]model.Event)
	for _, event := range events {
		key := fingerprintKey(event.GroupID, event.Fingerprint)
		record, ok := records[key]
		if !ok {
			record = &aggregate{record: model.FingerprintRecord{
				Fingerprint:   event.Fingerprint,
				GroupID:       event.GroupID,
				CanonicalKey:  event.CanonicalKey,
				ExceptionType: event.ExceptionType,
				Source:        event.Source,
				Template:      event.Template,
				FirstSeen:     event.Timestamp,
				LastSeen:      event.Timestamp,
				Count:         0,
			}}
			records[key] = record
		}
		if event.Timestamp.Before(record.record.FirstSeen) {
			record.record.FirstSeen = event.Timestamp
		}
		if event.Timestamp.After(record.record.LastSeen) {
			record.record.LastSeen = event.Timestamp
		}
		record.record.Count++
		if newerEvent(event, latestByGroup[event.GroupID]) {
			latestByGroup[event.GroupID] = event
		}
	}
	for _, old := range previous {
		key := fingerprintKey(old.GroupID, old.Fingerprint)
		if _, exists := records[key]; !exists {
			old.Current = false
			records[key] = &aggregate{record: old}
		}
	}

	result := make([]model.FingerprintRecord, 0, len(records))
	for _, aggregate := range records {
		record := aggregate.record
		record.Current = false
		result = append(result, record)
	}
	for groupID, event := range latestByGroup {
		for index := range result {
			if result[index].GroupID == groupID && result[index].Fingerprint == event.Fingerprint {
				result[index].Current = true
			}
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].GroupID != result[j].GroupID {
			return result[i].GroupID < result[j].GroupID
		}
		if !result[i].LastSeen.Equal(result[j].LastSeen) {
			return result[i].LastSeen.After(result[j].LastSeen)
		}
		return result[i].Fingerprint < result[j].Fingerprint
	})
	return result
}

func fingerprintKey(groupID, fingerprint string) string {
	return groupID + "\x1f" + fingerprint
}

func fingerprintsForGroups(all []model.FingerprintRecord, groupIDs []string) []model.FingerprintRecord {
	allowed := make(map[string]bool, len(groupIDs))
	for _, id := range groupIDs {
		allowed[id] = true
	}
	records := make([]model.FingerprintRecord, 0)
	for _, record := range all {
		if allowed[record.GroupID] {
			records = append(records, record)
		}
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].Count != records[j].Count {
			return records[i].Count > records[j].Count
		}
		if !records[i].LastSeen.Equal(records[j].LastSeen) {
			return records[i].LastSeen.After(records[j].LastSeen)
		}
		return records[i].Fingerprint < records[j].Fingerprint
	})
	return records
}

func buildGroup(groupID string, inputEvents []model.Event, records []model.FingerprintRecord, metadata groupMetadata) *model.Group {
	events := append([]model.Event(nil), inputEvents...)
	identity := events[0]
	sort.SliceStable(events, func(i, j int) bool {
		if !events[i].Timestamp.Equal(events[j].Timestamp) {
			return events[i].Timestamp.Before(events[j].Timestamp)
		}
		if !events[i].ReceivedAt.Equal(events[j].ReceivedAt) {
			return events[i].ReceivedAt.Before(events[j].ReceivedAt)
		}
		return events[i].ID < events[j].ID
	})
	first := events[0]
	latest := events[0]
	lastReceived := events[0]
	for _, event := range events[1:] {
		if event.Timestamp.After(latest.Timestamp) ||
			(event.Timestamp.Equal(latest.Timestamp) && event.ReceivedAt.After(latest.ReceivedAt)) {
			latest = event
		}
		if event.ReceivedAt.After(lastReceived.ReceivedAt) ||
			(event.ReceivedAt.Equal(lastReceived.ReceivedAt) && event.Timestamp.After(lastReceived.Timestamp)) {
			lastReceived = event
		}
	}
	canonicalKey := identity.CanonicalKey
	exceptionType := identity.ExceptionType
	source := identity.Source
	template := identity.Template
	if metadata.identityCanonical != "" {
		canonicalKey = metadata.identityCanonical
		exceptionType = metadata.identityException
		source = metadata.identitySource
		template = metadata.identityTemplate
	}

	group := &model.Group{
		ID:                 groupID,
		CanonicalKey:       canonicalKey,
		PrimaryFingerprint: latest.Fingerprint,
		ExceptionType:      exceptionType,
		Source:             source,
		Template:           template,
		FirstSeen:          first.Timestamp,
		LastSeen:           latest.Timestamp,
		Count:              len(events),
		LatestArrival:      lastReceived.Arrival,
		MergeID:            metadata.mergeID,
		Merged:             metadata.mergeID != "",
		MergedFrom:         metadata.mergedFrom,
		EventIDs:           make([]string, 0, len(events)),
		Fingerprints:       append([]model.FingerprintRecord(nil), records...),
	}
	for _, event := range events {
		group.EventIDs = append(group.EventIDs, event.ID)
	}
	for index := range group.Fingerprints {
		group.Fingerprints[index].Current = group.Fingerprints[index].Fingerprint == group.PrimaryFingerprint
	}
	representative := analysis.Representative(events)
	chosen := first
	for _, event := range events {
		if event.ID == representative.EventID {
			chosen = event
			break
		}
	}
	group.Classification = analysis.Classify(chosen)
	group.Classification.Title = exceptionType + " · " + template
	group.Summary = analysis.Summarize(exceptionType, source, template)
	group.Classification.Evidence = "grouped by exception type, source and stable template; " +
		group.Classification.Evidence
	group.Representative = representative
	return group
}

func newerEvent(left, right model.Event) bool {
	if right.ID == "" {
		return true
	}
	if left.Timestamp.After(right.Timestamp) {
		return true
	}
	if left.Timestamp.Equal(right.Timestamp) {
		return left.ReceivedAt.After(right.ReceivedAt)
	}
	return false
}

func cloneGroup(group *model.Group) *model.Group {
	clone := *group
	clone.Fingerprints = append([]model.FingerprintRecord(nil), group.Fingerprints...)
	clone.MergedFrom = append([]string(nil), group.MergedFrom...)
	clone.EventIDs = append([]string(nil), group.EventIDs...)
	return &clone
}
