package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func testSchema(t *testing.T) *SchemaIndex {
	t.Helper()
	data, err := os.ReadFile("schema.json")
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}
	var schema Schema
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatalf("decode schema: %v", err)
	}
	index, err := NewSchemaIndex(schema)
	if err != nil {
		t.Fatalf("index schema: %v", err)
	}
	return index
}

func testService(t *testing.T) (*Service, *Store) {
	t.Helper()
	root := t.TempDir()
	store, err := NewStore(root)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return NewService(store, testSchema(t)), store
}

func createTestDraft(t *testing.T, service *Service, id string, seed bool) *Draft {
	t.Helper()
	draft, err := service.CreateDraft(id, "测试申请人", "setup", seed)
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}
	return draft
}

func loadTestDraft(t *testing.T, store *Store, id string) *Draft {
	t.Helper()
	draft, err := store.LoadDraft(id)
	if err != nil {
		t.Fatalf("load draft: %v", err)
	}
	return draft
}

func TestSourceRefreshOnlyRecomputesUnconfirmedFields(t *testing.T) {
	service, store := testService(t)
	createTestDraft(t, service, "source-test", true)
	if _, err := service.ConfirmPage("source-test", "residence", "alice", true); err != nil {
		t.Fatalf("confirm residence: %v", err)
	}
	result, err := service.RefreshSources("source-test", SourceRefreshRequest{Actor: "alice"})
	if err != nil {
		t.Fatalf("refresh sources: %v", err)
	}
	if result.SourceVersion != 2 {
		t.Fatalf("source version = %d, want 2", result.SourceVersion)
	}
	if len(result.SkippedConfirmed) != 3 {
		t.Fatalf("skipped confirmed = %d, want 3", len(result.SkippedConfirmed))
	}
	foundEmployer := false
	for _, change := range result.UpdatedFields {
		if change.Key == "employer" {
			foundEmployer = true
		}
		if change.Key == "city" {
			t.Fatal("confirmed city must not be recomputed")
		}
	}
	if !foundEmployer {
		t.Fatal("unconfirmed employer should be recomputed")
	}
	draft := loadTestDraft(t, store, "source-test")
	if draft.Fields["city"].Value != "上海" {
		t.Fatalf("confirmed city changed to %v", draft.Fields["city"].Value)
	}
	if draft.Fields["employer"].Value != "星河数据工作室" {
		t.Fatalf("unconfirmed employer = %v", draft.Fields["employer"].Value)
	}
	if draft.Fields["monthly_income"].Value != 9600.0 {
		t.Fatalf("unconfirmed income = %v", draft.Fields["monthly_income"].Value)
	}
}

func TestConcurrentSaveReportsOnlyConflictingFields(t *testing.T) {
	service, store := testService(t)
	createTestDraft(t, service, "conflict-test", true)
	first, err := service.SavePage("conflict-test", SavePageRequest{
		Page:  "identity",
		Actor: "alice",
		Fields: map[string]FieldEdit{
			"email": {Value: "alice@example.local", BaseRevision: 0},
		},
	})
	if err != nil {
		t.Fatalf("first save: %v", err)
	}
	if len(first.Conflicts) != 0 || len(first.SavedFields) != 1 {
		t.Fatalf("unexpected first save result: %+v", first)
	}
	second, err := service.SavePage("conflict-test", SavePageRequest{
		Page:  "identity",
		Actor: "bob",
		Fields: map[string]FieldEdit{
			"email": {Value: "bob@example.local", BaseRevision: 0},
			"phone": {Value: "13900001111", BaseRevision: 0},
		},
	})
	if err != nil {
		t.Fatalf("second save: %v", err)
	}
	if len(second.SavedFields) != 1 || second.SavedFields[0].Key != "phone" {
		t.Fatalf("non-conflicting phone should save: %+v", second.SavedFields)
	}
	if len(second.Conflicts) != 1 || second.Conflicts[0].Key != "email" {
		t.Fatalf("email conflict missing: %+v", second.Conflicts)
	}
	draft := loadTestDraft(t, store, "conflict-test")
	if draft.Fields["email"].Value != "alice@example.local" {
		t.Fatalf("email overwritten: %v", draft.Fields["email"].Value)
	}
	if draft.Fields["phone"].Value != "13900001111" {
		t.Fatalf("phone not saved: %v", draft.Fields["phone"].Value)
	}

	sensitiveConflict, err := service.SavePage("conflict-test", SavePageRequest{
		Page:  "identity",
		Actor: "alice",
		Fields: map[string]FieldEdit{
			"phone": {Value: "13700002222", BaseRevision: 0},
		},
	})
	if err != nil {
		t.Fatalf("sensitive conflict save: %v", err)
	}
	if len(sensitiveConflict.Conflicts) != 1 {
		t.Fatalf("phone conflict missing")
	}
	conflict := sensitiveConflict.Conflicts[0]
	if conflict.CurrentValue != maskedValue || conflict.SubmittedValue != maskedValue {
		t.Fatalf("sensitive conflict leaked values: %+v", conflict)
	}
}

func TestSensitiveValuesAreScopedAndMasked(t *testing.T) {
	service, store := testService(t)
	createTestDraft(t, service, "privacy-test", true)
	maskedPage, err := service.GetPage("privacy-test", "identity", false)
	if err != nil {
		t.Fatalf("get masked page: %v", err)
	}
	var nationalID *FieldView
	for i := range maskedPage.Fields {
		if maskedPage.Fields[i].Key == "national_id" {
			nationalID = &maskedPage.Fields[i]
		}
	}
	if nationalID == nil || nationalID.Value != maskedValue || !nationalID.Masked {
		t.Fatalf("national id was not masked: %+v", nationalID)
	}
	revealedPage, err := service.GetPage("privacy-test", "identity", true)
	if err != nil {
		t.Fatalf("get revealed page: %v", err)
	}
	for _, field := range revealedPage.Fields {
		if field.Key == "national_id" && field.Value != "310101199001011234" {
			t.Fatalf("revealed national id = %v", field.Value)
		}
	}
	sources, err := service.Sources("privacy-test")
	if err != nil {
		t.Fatalf("get sources: %v", err)
	}
	for _, version := range sources.Versions {
		if version.Values["national_id"] != maskedValue {
			t.Fatalf("source leaked national id: %v", version.Values["national_id"])
		}
	}
	history, err := service.History("privacy-test")
	if err != nil || len(history) == 0 {
		t.Fatalf("get history: %v", err)
	}
	snapshot, err := service.Snapshot("privacy-test", history[0].Version)
	if err != nil {
		t.Fatalf("get snapshot: %v", err)
	}
	if snapshot.Fields["national_id"].Value != maskedValue {
		t.Fatalf("snapshot leaked national id: %v", snapshot.Fields["national_id"].Value)
	}
	_ = store
}

func countApprovalFiles(t *testing.T, store *Store) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(store.Root, "approvals"))
	if err != nil {
		t.Fatalf("read approvals: %v", err)
	}
	return len(entries)
}

func TestSubmitFailureRecoveryAndIdempotency(t *testing.T) {
	service, store := testService(t)
	createTestDraft(t, service, "submit-test", true)
	completeAndConfirmDraft(t, service, "submit-test")
	_, err := service.Submit("submit-test", SubmitRequest{
		Actor:           "tester",
		IdempotencyKey:  "stable-key",
		SimulateFailure: true,
	})
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Status != 503 {
		t.Fatalf("simulated failure = %v, want 503", err)
	}
	if got := countApprovalFiles(t, store); got != 0 {
		t.Fatalf("approval created during failure: %d", got)
	}
	draft := loadTestDraft(t, store, "submit-test")
	if draft.Approval.Status != StatusFailed {
		t.Fatalf("status after failure = %s", draft.Approval.Status)
	}
	first, err := service.Submit("submit-test", SubmitRequest{
		Actor:          "tester",
		IdempotencyKey: "stable-key",
	})
	if err != nil {
		t.Fatalf("retry submit: %v", err)
	}
	if first.Status != StatusPending || first.Replayed {
		t.Fatalf("retry result = %+v", first)
	}
	if got := countApprovalFiles(t, store); got != 1 {
		t.Fatalf("approval files after retry = %d, want 1", got)
	}
	second, err := service.Submit("submit-test", SubmitRequest{
		Actor:          "tester",
		IdempotencyKey: "stable-key",
	})
	if err != nil {
		t.Fatalf("replay submit: %v", err)
	}
	if !second.Replayed || second.Approval.ApprovalID != first.Approval.ApprovalID {
		t.Fatalf("replay did not reuse approval: %+v", second)
	}
	if got := countApprovalFiles(t, store); got != 1 {
		t.Fatalf("approval duplicated after replay: %d", got)
	}
	_, err = service.SavePage("submit-test", SavePageRequest{
		Page:  "identity",
		Actor: "tester",
		Fields: map[string]FieldEdit{
			"email": {Value: "later@example.local", BaseRevision: 1},
		},
	})
	if !errors.As(err, &appErr) || appErr.Code != "draft_locked" {
		t.Fatalf("submitted draft was not locked: %v", err)
	}
}

func completeAndConfirmDraft(t *testing.T, service *Service, id string) {
	t.Helper()
	values := map[string]any{
		"email":                "submit@example.local",
		"phone":                "13600001111",
		"housing_status":       "family",
		"dependents":           2.0,
		"declaration_accepted": true,
		"signature_name":       "林知夏",
	}
	for _, page := range service.schema.Schema.Pages {
		var draft *Draft
		draft, err := service.store.LoadDraft(id)
		if err != nil {
			t.Fatalf("load draft for page %s: %v", page.ID, err)
		}
		edits := make(map[string]FieldEdit)
		for _, field := range service.schema.PageFields(page.ID) {
			value, replace := values[field.Key]
			state := draft.Fields[field.Key]
			if replace {
				edits[field.Key] = FieldEdit{Value: value, BaseRevision: state.Revision}
			}
		}
		if len(edits) > 0 {
			if _, err := service.SavePage(id, SavePageRequest{Page: page.ID, Actor: "tester", Fields: edits}); err != nil {
				t.Fatalf("fill page %s: %v", page.ID, err)
			}
		}
		if _, err := service.ConfirmPage(id, page.ID, "tester", true); err != nil {
			t.Fatalf("confirm page %s: %v", page.ID, err)
		}
	}
}

func TestPrefillComesFromLocalMockAndMasksSensitiveCandidates(t *testing.T) {
	service, _ := testService(t)
	createTestDraft(t, service, "prefill-test", true)
	masked, err := service.Prefill("prefill-test", "identity", false)
	if err != nil {
		t.Fatalf("masked prefill: %v", err)
	}
	if masked.Source != "local-mock" {
		t.Fatalf("prefill source = %q", masked.Source)
	}
	for _, candidate := range masked.Candidates {
		if candidate.FieldKey == "national_id" {
			if candidate.Value != maskedValue || !candidate.Masked {
				t.Fatalf("sensitive candidate leaked: %+v", candidate)
			}
		}
	}
	revealed, err := service.Prefill("prefill-test", "identity", true)
	if err != nil {
		t.Fatalf("revealed prefill: %v", err)
	}
	if len(revealed.Candidates) == 0 {
		t.Fatal("expected local mock candidates")
	}
	for _, candidate := range revealed.Candidates {
		if candidate.FieldKey == "national_id" && candidate.Masked {
			t.Fatal("revealed prefill should be usable on the active page")
		}
	}
}
