package store

import (
	"os"
	"path/filepath"
	"testing"

	"codesum/internal/model"
)

func TestSummaryAndReviewPersistence(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	st, state, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	state.Files["f1"] = &model.FileRecord{ID: "f1", Path: "a.go", Status: "active"}
	if err := st.SaveState(state); err != nil {
		t.Fatal(err)
	}

	summary := &model.FileSummary{FileID: "f1", Path: "a.go", Revisions: 1}
	if err := st.SaveSummary(summary); err != nil {
		t.Fatal(err)
	}

	// A later failure for another file must leave f1's summary intact.
	if _, err := st.LoadSummary("missing"); !os.IsNotExist(err) {
		t.Fatalf("missing summary error = %v", err)
	}
	got, err := st.LoadSummary("f1")
	if err != nil || got.Revisions != 1 {
		t.Fatalf("completed summary altered: %+v err=%v", got, err)
	}

	if _, err := st.UpsertReview("f1", func(review *model.Review) {
		review.Confirmed = true
		review.Paragraphs = []string{"ok"}
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertReview("f1", func(review *model.Review) {
		review.Comments = append(review.Comments, model.Comment{Text: "note"})
	}); err != nil {
		t.Fatal(err)
	}

	reopened, _, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	review, ok, err := reopened.GetReview("f1")
	if err != nil || !ok || !review.Confirmed || len(review.Comments) != 1 {
		t.Fatalf("review not persisted: ok=%v err=%v review=%+v", ok, err, review)
	}

	entries, err := reopened.ListSummaries()
	if err != nil || len(entries) != 1 {
		t.Fatalf("summaries = %d err=%v", len(entries), err)
	}
}

func TestStateRoundTrip(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	st, state, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	state.AnalyzeCount = 3
	state.DuplicateHits = 2
	if err := st.SaveState(state); err != nil {
		t.Fatal(err)
	}
	_, reloaded, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.AnalyzeCount != 3 || reloaded.DuplicateHits != 2 {
		t.Fatalf("counters lost: %+v", reloaded)
	}
}
