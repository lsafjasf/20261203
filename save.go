package main

import (
	"reflect"
	"sort"
)

type normalizedEdit struct {
	field FieldSchema
	value any
	base  int64
}

func (s *Service) SavePage(id string, request SavePageRequest) (*SavePageResult, error) {
	if _, exists := s.schema.Pages[request.Page]; !exists {
		return nil, notFound("页面不存在")
	}
	pageFields := s.schema.PageFields(request.Page)
	fieldMap := make(map[string]FieldSchema, len(pageFields))
	for _, field := range pageFields {
		fieldMap[field.Key] = field
	}
	edits := make(map[string]normalizedEdit, len(request.Fields))
	for key, edit := range request.Fields {
		field, exists := fieldMap[key]
		if !exists {
			return nil, badInput("字段不属于当前页面")
		}
		value, err := normalizeValue(field, edit.Value)
		if err != nil {
			return nil, badInput(err.Error())
		}
		edits[key] = normalizedEdit{field: field, value: value, base: edit.BaseRevision}
	}
	for key := range request.Confirm {
		if _, exists := fieldMap[key]; !exists {
			return nil, badInput("确认字段不属于当前页面")
		}
	}
	actor := normalizeActor(request.Actor)

	s.mu.Lock()
	defer s.mu.Unlock()
	draft, err := s.store.LoadDraft(id)
	if err != nil {
		return nil, err
	}
	if approvalCreationLocked(draft.Approval.Status) {
		return nil, conflictError("draft_locked", "审批已进入创建或审批流程，草稿已锁定")
	}
	changed := make(map[string]bool)
	edited := make(map[string]bool)
	result := &SavePageResult{
		Revision:    draft.Revision,
		Snapshot:    draft.Revision,
		SavedFields: []FieldChange{},
		Conflicts:   []FieldConflict{},
	}
	conflicted := make(map[string]bool)
	at := nowUTC()
	for key, edit := range edits {
		state := draft.Fields[key]
		if state == nil {
			state = &FieldState{}
			draft.Fields[key] = state
		}
		if edit.base < state.Revision && !reflect.DeepEqual(state.Value, edit.value) {
			conflicted[key] = true
			result.Conflicts = append(result.Conflicts, FieldConflict{
				Key:              key,
				Label:            edit.field.Label,
				Sensitive:        edit.field.Sensitive,
				CurrentValue:     maskedDisplay(edit.field, state.Value),
				SubmittedValue:   maskedDisplay(edit.field, edit.value),
				CurrentRevision:  state.Revision,
				CurrentUpdatedBy: state.UpdatedBy,
				CurrentUpdatedAt: state.UpdatedAt,
			})
			continue
		}
		if !reflect.DeepEqual(state.Value, edit.value) {
			state.Value = edit.value
			state.Confirmed = false
			state.Revision++
			state.UpdatedAt = timestampPtr(at)
			state.UpdatedBy = actor
			state.ConfirmedAt = nil
			state.ConfirmedBy = ""
			changed[key] = true
			edited[key] = true
		}
	}
	for key, desired := range request.Confirm {
		if conflicted[key] {
			continue
		}
		state := draft.Fields[key]
		if state == nil {
			state = &FieldState{}
			draft.Fields[key] = state
		}
		if state.Confirmed == desired {
			continue
		}
		state.Confirmed = desired
		if !edited[key] {
			state.Revision++
		}
		state.UpdatedAt = timestampPtr(at)
		state.UpdatedBy = actor
		if desired {
			state.ConfirmedAt = timestampPtr(at)
			state.ConfirmedBy = actor
		} else {
			state.ConfirmedAt = nil
			state.ConfirmedBy = ""
		}
		changed[key] = true
	}
	if len(changed) > 0 {
		draft.Revision++
		draft.UpdatedAt = at
		result.Revision = draft.Revision
		result.Snapshot = draft.Revision
		changedKeys := make([]string, 0, len(changed))
		for key := range changed {
			changedKeys = append(changedKeys, key)
			field := fieldMap[key]
			state := draft.Fields[key]
			result.SavedFields = append(result.SavedFields, FieldChange{
				Key:       key,
				Label:     field.Label,
				Revision:  state.Revision,
				Confirmed: state.Confirmed,
				Sensitive: field.Sensitive,
			})
		}
		sort.Strings(changedKeys)
		sort.Slice(result.SavedFields, func(i, j int) bool {
			return result.SavedFields[i].Key < result.SavedFields[j].Key
		})
		if err := s.store.SaveDraft(draft); err != nil {
			return nil, err
		}
		if err := s.saveSnapshot(draft, actor, pageChangedReason(request.Page), changedKeys); err != nil {
			return nil, err
		}
	}
	sort.Slice(result.Conflicts, func(i, j int) bool {
		return result.Conflicts[i].Key < result.Conflicts[j].Key
	})
	return result, nil
}

func (s *Service) ConfirmPage(id, pageID, actor string, confirmed bool) (*SavePageResult, error) {
	if _, exists := s.schema.Pages[pageID]; !exists {
		return nil, notFound("页面不存在")
	}
	actor = normalizeActor(actor)
	s.mu.Lock()
	defer s.mu.Unlock()
	draft, err := s.store.LoadDraft(id)
	if err != nil {
		return nil, err
	}
	if approvalCreationLocked(draft.Approval.Status) {
		return nil, conflictError("draft_locked", "审批已进入创建或审批流程，草稿已锁定")
	}
	result := &SavePageResult{
		Revision:    draft.Revision,
		Snapshot:    draft.Revision,
		SavedFields: []FieldChange{},
		Conflicts:   []FieldConflict{},
	}
	changedKeys := make([]string, 0, 8)
	at := nowUTC()
	for _, field := range s.schema.PageFields(pageID) {
		state := draft.Fields[field.Key]
		if state == nil {
			state = &FieldState{}
			draft.Fields[field.Key] = state
		}
		if state.Confirmed == confirmed {
			continue
		}
		state.Confirmed = confirmed
		state.Revision++
		state.UpdatedAt = timestampPtr(at)
		state.UpdatedBy = actor
		if confirmed {
			state.ConfirmedAt = timestampPtr(at)
			state.ConfirmedBy = actor
		} else {
			state.ConfirmedAt = nil
			state.ConfirmedBy = ""
		}
		changedKeys = append(changedKeys, field.Key)
		result.SavedFields = append(result.SavedFields, FieldChange{
			Key:       field.Key,
			Label:     field.Label,
			Revision:  state.Revision,
			Confirmed: state.Confirmed,
			Sensitive: field.Sensitive,
		})
	}
	if len(changedKeys) > 0 {
		draft.Revision++
		draft.UpdatedAt = at
		result.Revision = draft.Revision
		result.Snapshot = draft.Revision
		sort.Strings(changedKeys)
		if err := s.store.SaveDraft(draft); err != nil {
			return nil, err
		}
		reason := "confirm_page:" + pageID
		if !confirmed {
			reason = "unconfirm_page:" + pageID
		}
		if err := s.saveSnapshot(draft, actor, reason, changedKeys); err != nil {
			return nil, err
		}
	}
	return result, nil
}
