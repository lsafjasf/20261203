package main

import (
	"sort"
)

func (s *Service) RefreshSources(id string, request SourceRefreshRequest) (*SourceRefreshResult, error) {
	actor := normalizeActor(request.Actor)
	explicit := make(map[string]any, len(request.Updates))
	for key, raw := range request.Updates {
		field, exists := s.schema.Fields[key]
		if !exists {
			return nil, badInput("来源更新包含未知字段")
		}
		if field.SourceRef == "" {
			return nil, badInput("该字段没有可更新来源")
		}
		value, err := normalizeValue(field, raw)
		if err != nil {
			return nil, badInput(err.Error())
		}
		explicit[key] = value
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	draft, err := s.store.LoadDraft(id)
	if err != nil {
		return nil, err
	}
	if approvalCreationLocked(draft.Approval.Status) {
		return nil, conflictError("draft_locked", "审批已进入创建或审批流程，草稿已锁定")
	}
	sources, err := s.store.LoadSources(id)
	if err != nil {
		return nil, err
	}
	baseValues := mockSeedSource()
	nextVersion := 1
	if len(sources.Versions) > 0 {
		latest := sources.Versions[len(sources.Versions)-1]
		baseValues = cloneAnyMap(latest.Values)
		nextVersion = latest.Version + 1
	}
	changes := explicit
	if len(changes) == 0 {
		changes = nextMockSourceValues(baseValues, nextVersion)
	}
	mergedValues := cloneAnyMap(baseValues)
	for key, value := range changes {
		mergedValues[key] = value
	}
	at := nowUTC()
	sources.Versions = append(sources.Versions, SourceVersion{
		Version:   nextVersion,
		Kind:      "local-mock",
		Actor:     actor,
		CreatedAt: at,
		Values:    cloneAnyMap(mergedValues),
		Changes:   cloneAnyMap(changes),
	})
	if err := s.store.SaveSources(sources); err != nil {
		return nil, err
	}

	result := &SourceRefreshResult{
		Revision:         draft.Revision,
		SourceVersion:    nextVersion,
		Snapshot:         draft.Revision,
		UpdatedFields:    []FieldChange{},
		SkippedConfirmed: []FieldChange{},
	}
	changedKeys := make([]string, 0, len(changes))
	for _, field := range s.schema.Schema.Fields {
		if field.SourceRef == "" {
			continue
		}
		raw, exists := mergedValues[field.Key]
		if !exists {
			continue
		}
		value, err := normalizeValue(field, raw)
		if err != nil {
			return nil, err
		}
		state := draft.Fields[field.Key]
		if state == nil {
			state = &FieldState{}
			draft.Fields[field.Key] = state
		}
		if state.Confirmed {
			result.SkippedConfirmed = append(result.SkippedConfirmed, FieldChange{
				Key:       field.Key,
				Label:     field.Label,
				Revision:  state.Revision,
				Confirmed: true,
				Sensitive: field.Sensitive,
			})
			continue
		}
		if !valuesEqual(state.Value, value) {
			state.Value = value
			state.Revision++
			state.UpdatedAt = timestampPtr(at)
			state.UpdatedBy = "local-mock"
			changedKeys = append(changedKeys, field.Key)
			result.UpdatedFields = append(result.UpdatedFields, FieldChange{
				Key:       field.Key,
				Label:     field.Label,
				Revision:  state.Revision,
				Confirmed: state.Confirmed,
				Sensitive: field.Sensitive,
			})
		}
	}
	draft.Revision++
	draft.UpdatedAt = at
	result.Revision = draft.Revision
	result.Snapshot = draft.Revision
	sort.Strings(changedKeys)
	sort.Slice(result.UpdatedFields, func(i, j int) bool {
		return result.UpdatedFields[i].Key < result.UpdatedFields[j].Key
	})
	sort.Slice(result.SkippedConfirmed, func(i, j int) bool {
		return result.SkippedConfirmed[i].Key < result.SkippedConfirmed[j].Key
	})
	if err := s.store.SaveDraft(draft); err != nil {
		return nil, err
	}
	if err := s.saveSnapshot(draft, actor, "source_refresh", changedKeys); err != nil {
		return nil, err
	}
	return result, nil
}

func valuesEqual(left, right any) bool {
	switch leftValue := left.(type) {
	case nil:
		return right == nil
	case string:
		rightValue, ok := right.(string)
		return ok && leftValue == rightValue
	case float64:
		rightValue, ok := right.(float64)
		return ok && leftValue == rightValue
	case bool:
		rightValue, ok := right.(bool)
		return ok && leftValue == rightValue
	}
	return false
}

func (s *Service) Sources(id string) (*SourceFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.store.LoadDraft(id); err != nil {
		return nil, err
	}
	sources, err := s.store.LoadSources(id)
	if err != nil {
		return nil, err
	}
	masked := &SourceFile{DraftID: sources.DraftID, Versions: make([]SourceVersion, 0, len(sources.Versions))}
	for _, version := range sources.Versions {
		version.Values = maskSourceValues(version.Values, s.schema.Fields)
		version.Changes = maskSourceValues(version.Changes, s.schema.Fields)
		masked.Versions = append(masked.Versions, version)
	}
	return masked, nil
}

func maskSourceValues(values map[string]any, fields map[string]FieldSchema) map[string]any {
	masked := make(map[string]any, len(values))
	for key, value := range values {
		field, exists := fields[key]
		if exists && field.Sensitive {
			masked[key] = maskedDisplay(field, value)
			continue
		}
		masked[key] = value
	}
	return masked
}
