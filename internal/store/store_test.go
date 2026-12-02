package store

import (
	"path/filepath"
	"testing"

	"docguard/internal/model"
)

func TestSaveSearchAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "records.json")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	rec := &model.Record{
		ID:           "abc123",
		Source:       "https://docs.example.com/x",
		Content:      "call the tool please",
		Reason:       "TOOL_CALL: test",
		FindingCodes: []string{"TOOL_CALL"},
		Status:       model.StatusQuarantined,
		CreatedAt:    "2026-12-03T00:00:00Z",
		UpdatedAt:    "2026-12-03T00:00:00Z",
	}
	if err := st.Save(rec); err != nil {
		t.Fatal(err)
	}

	got := st.Search(model.SearchQuery{Keyword: "tool"})
	if len(got) != 1 || got[0].ID != "abc123" {
		t.Fatalf("keyword search failed: %+v", got)
	}
	if len(st.Search(model.SearchQuery{Status: model.StatusReleased})) != 0 {
		t.Fatal("status filter should exclude quarantined record")
	}
	if len(st.Search(model.SearchQuery{Code: "TOOL_CALL"})) != 1 {
		t.Fatal("code filter should match")
	}

	_, err = st.Mutate("abc123", func(r *model.Record) error {
		r.Status = model.StatusReleased
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := reopened.Get("abc123")
	if err != nil || r2.Status != model.StatusReleased {
		t.Fatalf("persisted state mismatch: %+v err=%v", r2, err)
	}
	if _, err := reopened.Get("missing"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	// Defensive copy: mutating a returned record must not change the store.
	r2.Status = "tampered"
	again, _ := reopened.Get("abc123")
	if again.Status != model.StatusReleased {
		t.Fatal("store returned mutable internal state")
	}
}
