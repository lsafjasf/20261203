package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

type Service struct {
	store  *Store
	schema *SchemaIndex
	mu     sync.Mutex
}

func NewService(store *Store, schema *SchemaIndex) *Service {
	return &Service{store: store, schema: schema}
}

func (s *Service) CreateDraft(id, applicant, actor string, seed bool) (*Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.createDraftLocked(id, applicant, actor, seed)
}

func (s *Service) createDraftLocked(id, applicant, actor string, seed bool) (*Draft, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		id = randomID("app-")
	}
	if !ValidResourceID(id) {
		return nil, badInput("草稿 ID 只能包含字母、数字、下划线和连字符")
	}
	if _, err := s.store.LoadDraft(id); err == nil {
		return nil, conflictError("draft_exists", "草稿 ID 已存在")
	} else if !errors.Is(err, ErrDraftNotFound) {
		return nil, err
	}
	applicant = strings.TrimSpace(applicant)
	if applicant == "" {
		applicant = "申请人"
	}
	if len([]rune(applicant)) > 80 {
		return nil, badInput("申请人名称过长")
	}
	actor = normalizeActor(actor)
	createdAt := nowUTC()
	draft := &Draft{
		ID:            id,
		Applicant:     applicant,
		CreatedAt:     createdAt,
		UpdatedAt:     createdAt,
		Revision:      0,
		SchemaVersion: s.schema.Schema.Version,
		Fields:        make(map[string]*FieldState, len(s.schema.Schema.Fields)),
		Approval:      ApprovalState{Status: StatusDraft, Attempts: []SubmissionAttempt{}},
	}
	for _, field := range s.schema.Schema.Fields {
		var zero any
		if field.Type == "checkbox" {
			zero = false
		} else if field.Type == "number" {
			zero = nil
		} else {
			zero = ""
		}
		draft.Fields[field.Key] = newFieldState(zero, actor, createdAt)
	}
	sources := &SourceFile{DraftID: id, Versions: []SourceVersion{}}
	if seed {
		seedValues := mockSeedSource()
		for key, raw := range seedValues {
			field, exists := s.schema.Fields[key]
			if !exists {
				continue
			}
			value, err := normalizeValue(field, raw)
			if err == nil {
				draft.Fields[key].Value = value
			}
		}
		sources.Versions = append(sources.Versions, SourceVersion{
			Version:   1,
			Kind:      "local-mock",
			Actor:     "local-mock",
			CreatedAt: createdAt,
			Values:    cloneAnyMap(seedValues),
			Changes:   cloneAnyMap(seedValues),
		})
	}
	if err := s.store.CreateDraft(draft); err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, conflictError("draft_exists", "草稿 ID 已存在")
		}
		return nil, err
	}
	if err := s.store.SaveSources(sources); err != nil {
		return nil, err
	}
	if err := s.saveSnapshot(draft, actor, "created", nil); err != nil {
		return nil, err
	}
	return draft, nil
}

func (s *Service) EnsureDemo() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.store.LoadDraft("demo"); err == nil {
		return nil
	} else if !errors.Is(err, ErrDraftNotFound) {
		return err
	}
	draft, err := s.createDraftLocked("demo", "演示申请人", "local-mock", true)
	if err != nil {
		return err
	}
	for key, raw := range mockDemoExtras() {
		field, exists := s.schema.Fields[key]
		if !exists {
			continue
		}
		value, normalizeErr := normalizeValue(field, raw)
		if normalizeErr != nil {
			return normalizeErr
		}
		draft.Fields[key].Value = value
	}
	draft.UpdatedAt = nowUTC()
	if err := s.store.SaveDraft(draft); err != nil {
		return err
	}
	return s.saveSnapshot(draft, "local-mock", "demo-seeded", nil)
}

func (s *Service) GetOverview(id string) (*DraftOverview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	draft, err := s.store.LoadDraft(id)
	if err != nil {
		return nil, err
	}
	overview := &DraftOverview{
		ID:          draft.ID,
		Applicant:   draft.Applicant,
		Revision:    draft.Revision,
		UpdatedAt:   draft.UpdatedAt,
		Approval:    draft.Approval,
		TotalFields: len(s.schema.Schema.Fields),
	}
	pageProgress := make(map[string]*PageProgress, len(s.schema.Pages))
	for _, page := range s.schema.Schema.Pages {
		pageProgress[page.ID] = &PageProgress{ID: page.ID, Title: page.Title}
	}
	for _, field := range s.schema.Schema.Fields {
		state := draft.Fields[field.Key]
		progress := pageProgress[field.Page]
		progress.Total++
		if !requiredEmpty(field, state) {
			overview.CompletedFields++
			progress.Completed++
		}
		if state != nil && state.Confirmed {
			overview.ConfirmedFields++
			progress.Confirmed++
		}
	}
	for _, page := range s.schema.Schema.Pages {
		overview.PageProgress = append(overview.PageProgress, *pageProgress[page.ID])
	}
	return overview, nil
}

func (s *Service) GetPage(id, pageID string, revealSensitive bool) (*PageView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	page, exists := s.schema.Pages[pageID]
	if !exists {
		return nil, notFound("页面不存在")
	}
	draft, err := s.store.LoadDraft(id)
	if err != nil {
		return nil, err
	}
	sources, err := s.store.LoadSources(id)
	if err != nil {
		return nil, err
	}
	versions, err := s.store.ListSnapshotVersions(id)
	if err != nil {
		return nil, err
	}
	view := &PageView{
		DraftID:      draft.ID,
		Applicant:    draft.Applicant,
		Page:         page,
		PageNumber:   s.schema.PageNumber(pageID),
		TotalPages:   len(s.schema.PageOrder),
		PreviousPage: s.schema.PreviousPage(pageID),
		NextPage:     s.schema.NextPage(pageID),
		Revision:     draft.Revision,
		Approval:     draft.Approval,
		VersionCount: len(versions),
		Source:       sourceSummary(sources),
		Fields:       []FieldView{},
	}
	for _, field := range s.schema.PageFields(pageID) {
		state := draft.Fields[field.Key]
		if state == nil {
			state = &FieldState{Value: ""}
		}
		fieldView := fieldToView(field, state, revealSensitive)
		view.Fields = append(view.Fields, fieldView)
	}
	if view.Approval.Attempts == nil {
		view.Approval.Attempts = []SubmissionAttempt{}
	}
	return view, nil
}

func sourceSummary(sources *SourceFile) SourceSummary {
	summary := SourceSummary{Kind: "local-mock", Version: 0}
	if len(sources.Versions) > 0 {
		latest := sources.Versions[len(sources.Versions)-1]
		summary.Kind = latest.Kind
		summary.Version = latest.Version
		createdAt := latest.CreatedAt
		summary.UpdatedAt = &createdAt
	}
	return summary
}

func fieldToView(field FieldSchema, state *FieldState, revealSensitive bool) FieldView {
	view := FieldView{
		Key:         field.Key,
		Label:       field.Label,
		Type:        field.Type,
		Required:    field.Required,
		Sensitive:   field.Sensitive,
		SourceRef:   field.SourceRef,
		Help:        field.Help,
		Options:     field.Options,
		Confirmed:   state.Confirmed,
		Revision:    state.Revision,
		UpdatedAt:   state.UpdatedAt,
		UpdatedBy:   state.UpdatedBy,
		ConfirmedAt: state.ConfirmedAt,
	}
	if field.Sensitive && !revealSensitive && !isEmptyValue(state.Value) {
		view.Value = maskedValue
		view.Masked = true
	} else {
		view.Value = state.Value
	}
	return view
}

func (s *Service) saveSnapshot(draft *Draft, actor, reason string, changed []string) error {
	approval := draft.Approval
	approval.Attempts = append([]SubmissionAttempt(nil), approval.Attempts...)
	changedFields := append([]string{}, changed...)
	if changedFields == nil {
		changedFields = []string{}
	}
	snapshot := &Snapshot{
		DraftID:       draft.ID,
		Version:       draft.Revision,
		CreatedAt:     nowUTC(),
		Actor:         actor,
		Reason:        reason,
		ChangedFields: changedFields,
		Fields:        cloneFields(draft.Fields),
		Approval:      approval,
	}
	return s.store.SaveSnapshot(snapshot)
}

func (s *Service) History(id string) ([]HistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.store.LoadDraft(id); err != nil {
		return nil, err
	}
	versions, err := s.store.ListSnapshotVersions(id)
	if err != nil {
		return nil, err
	}
	entries := make([]HistoryEntry, 0, len(versions))
	for i := len(versions) - 1; i >= 0; i-- {
		snapshot, err := s.store.LoadSnapshot(id, versions[i])
		if err != nil {
			return nil, err
		}
		entries = append(entries, HistoryEntry{
			Version:        snapshot.Version,
			CreatedAt:      snapshot.CreatedAt,
			Actor:          snapshot.Actor,
			Reason:         snapshot.Reason,
			ChangedFields:  snapshot.ChangedFields,
			ApprovalStatus: snapshot.Approval.Status,
		})
	}
	return entries, nil
}

func (s *Service) Snapshot(id string, version int64) (*SnapshotView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot, err := s.store.LoadSnapshot(id, version)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, notFound("版本快照不存在")
		}
		return nil, err
	}
	view := &SnapshotView{
		Version:   snapshot.Version,
		CreatedAt: snapshot.CreatedAt,
		Actor:     snapshot.Actor,
		Reason:    snapshot.Reason,
		Fields:    make(map[string]FieldView, len(snapshot.Fields)),
	}
	for key, state := range snapshot.Fields {
		field, exists := s.schema.Fields[key]
		if !exists || state == nil {
			continue
		}
		view.Fields[key] = fieldToView(field, state, false)
	}
	return view, nil
}

func (s *Service) ListDrafts() ([]*DraftOverview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	drafts, err := s.store.ListDrafts()
	if err != nil {
		return nil, err
	}
	result := make([]*DraftOverview, 0, len(drafts))
	for _, draft := range drafts {
		overview := &DraftOverview{
			ID:          draft.ID,
			Applicant:   draft.Applicant,
			Revision:    draft.Revision,
			UpdatedAt:   draft.UpdatedAt,
			Approval:    draft.Approval,
			TotalFields: len(s.schema.Schema.Fields),
		}
		for _, field := range s.schema.Schema.Fields {
			state := draft.Fields[field.Key]
			if !requiredEmpty(field, state) {
				overview.CompletedFields++
			}
			if state != nil && state.Confirmed {
				overview.ConfirmedFields++
			}
		}
		result = append(result, overview)
	}
	return result, nil
}

func pageChangedReason(page string) string {
	return fmt.Sprintf("save_page:%s", page)
}

func timestampPtr(at time.Time) *time.Time {
	return &at
}
