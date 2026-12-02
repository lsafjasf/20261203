package store

import (
	"path/filepath"
	"testing"
	"time"

	"codereview/internal/models"
	"codereview/internal/suggest"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := New(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return st.WithSuggester(suggest.New())
}

func sampleThread(id, file string, line int, body string) models.Thread {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	return models.Thread{ID: id, File: file, Line: line, Author: "alice", Body: body, CreatedAt: now, UpdatedAt: now}
}

func TestMergeThreadsSameLinePreservesSources(t *testing.T) {
	st := newTestStore(t)
	inputs := []MergeInput{
		{Thread: sampleThread("t1", "a.go", 7, "sql injection"), CategorySuggest: "security", SeveritySuggest: "critical"},
		{Thread: sampleThread("t2", "a.go", 7, "credential leak"), CategorySuggest: "security", SeveritySuggest: "high"},
		{Thread: sampleThread("t3", "b.go", 3, "typo in doc"), CategorySuggest: "documentation", SeveritySuggest: "info"},
	}
	res, err := st.MergeThreads(inputs)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if res.Added != 2 || res.Merged != 1 {
		t.Fatalf("unexpected merge counts: %+v", res)
	}
	findings, _ := st.Snapshot()
	var merged *models.Finding
	for _, f := range findings {
		if f.File == "a.go" {
			merged = f
		}
	}
	if merged == nil || len(merged.Sources) != 2 {
		t.Fatalf("expected 2 preserved sources, got %+v", merged)
	}
	if merged.SeveritySuggested != "critical" {
		t.Fatalf("expected highest severity suggestion, got %q", merged.SeveritySuggested)
	}

	// Re-merging the same threads must not duplicate sources.
	if _, err := st.MergeThreads(inputs[:1]); err != nil {
		t.Fatalf("remerge: %v", err)
	}
	findings, _ = st.Snapshot()
	for _, f := range findings {
		if f.File == "a.go" && len(f.Sources) != 2 {
			t.Fatalf("sources duplicated on remerge: %d", len(f.Sources))
		}
	}
}

func TestResolvedFindingNeverReopens(t *testing.T) {
	st := newTestStore(t)
	in := MergeInput{Thread: sampleThread("t1", "a.go", 7, "bug"), CategorySuggest: "bug", SeveritySuggest: "high"}
	if _, err := st.MergeThreads([]MergeInput{in}); err != nil {
		t.Fatal(err)
	}
	findings, _ := st.Snapshot()
	id := findings[0].ID
	if _, err := st.SetResolve(id, "lead", true, "fixed"); err != nil {
		t.Fatal(err)
	}

	// New thread on the same location + another scan must keep it resolved.
	in2 := MergeInput{Thread: sampleThread("t2", "a.go", 7, "still a bug"), CategorySuggest: "bug", SeveritySuggest: "high"}
	if _, err := st.MergeThreads([]MergeInput{in, in2}); err != nil {
		t.Fatal(err)
	}
	f, err := st.Find(id)
	if err != nil {
		t.Fatal(err)
	}
	if f.Status != models.StatusResolved {
		t.Fatalf("resolved finding reopened: %s", f.Status)
	}
	if len(f.Sources) != 2 {
		t.Fatalf("new evidence should still be recorded as source: %d", len(f.Sources))
	}

	if stale, err := st.MarkStale([]string{"a.go"}); err != nil || stale != 0 {
		t.Fatalf("resolved finding must not be marked stale, got %d err=%v", stale, err)
	}
}

func TestSeverityLockAndConflict(t *testing.T) {
	st := newTestStore(t)
	in := MergeInput{Thread: sampleThread("t1", "a.go", 7, "bug"), CategorySuggest: "bug", SeveritySuggest: "high"}
	if _, err := st.MergeThreads([]MergeInput{in}); err != nil {
		t.Fatal(err)
	}
	findings, _ := st.Snapshot()
	id := findings[0].ID

	if _, err := st.UpdateCategory(id, EditRequest{Author: "alice", Value: "style", BaseRevision: 0}); err != nil {
		t.Fatal(err)
	}
	// Bob edits against a stale revision -> conflict recorded, value unchanged.
	if _, err := st.UpdateCategory(id, EditRequest{Author: "bob", Value: "security", BaseRevision: 0}); err != ErrConflict {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
	f, _ := st.Find(id)
	if f.Conflict == nil || !f.Conflict.Open || len(f.Conflict.Attempts) != 1 {
		t.Fatalf("conflict not recorded: %+v", f.Conflict)
	}
	if f.Category != "style" {
		t.Fatalf("conflicting edit must not change value: %s", f.Category)
	}

	if _, err := st.SetSeverityLock(id, "alice", true); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateSeverity(id, EditRequest{Author: "bob", Value: "low", BaseRevision: f.Revision}); err != ErrSeverityLocked {
		t.Fatalf("expected ErrSeverityLocked, got %v", err)
	}
}

func TestCommentVersioning(t *testing.T) {
	st := newTestStore(t)
	in := MergeInput{Thread: sampleThread("t1", "a.go", 7, "original"), CategorySuggest: "bug", SeveritySuggest: "low"}
	if _, err := st.MergeThreads([]MergeInput{in}); err != nil {
		t.Fatal(err)
	}
	findings, _ := st.Snapshot()
	id := findings[0].ID

	if _, err := st.UpdateComment(id, EditRequest{Author: "alice", Value: "first edit", BaseRevision: 0}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateComment(id, EditRequest{Author: "bob", Value: "second edit", BaseRevision: 1}); err != nil {
		t.Fatal(err)
	}
	f, _ := st.Find(id)
	if len(f.CommentVersions) != 2 || f.Comment != "second edit" {
		t.Fatalf("unexpected comment history: %+v", f.CommentVersions)
	}
}

func TestPersistReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "store.json")
	st, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	st.WithSuggester(suggest.New())
	in := MergeInput{Thread: sampleThread("t1", "a.go", 7, "bug"), CategorySuggest: "bug", SeveritySuggest: "high"}
	if _, err := st.MergeThreads([]MergeInput{in}); err != nil {
		t.Fatal(err)
	}
	if err := st.RememberFiles(
		map[string]models.FileState{"a.go": {Hash: "h1", Lines: 2, UpdatedAt: time.Now()}},
		map[string]time.Time{"t1.json": time.Now()}, time.Now(),
	); err != nil {
		t.Fatal(err)
	}

	reloaded, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	findings, state := reloaded.Snapshot()
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding after reload, got %d", len(findings))
	}
	if state.Scans != 1 || len(state.ThreadFiles) != 1 || len(state.Files) != 1 {
		t.Fatalf("state not reloaded: %+v", state)
	}
}
