package scanner

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"codereview/internal/store"
	"codereview/internal/suggest"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newScannerFixture(t *testing.T) (*Scanner, string, string, string) {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(root, "src")
	threads := filepath.Join(root, "threads")
	data := filepath.Join(root, "data", "store.json")

	writeFile(t, filepath.Join(src, "a.go"), "package a\nfunc A() {}\n")
	writeFile(t, filepath.Join(threads, "t1.json"), `{
  "id":"t1","file":"a.go","line":2,"author":"alice",
  "body":"sql injection risk here","createdAt":"2026-12-01T00:00:00Z","updatedAt":"2026-12-01T00:00:00Z"
}`)

	st, err := store.New(data)
	if err != nil {
		t.Fatal(err)
	}
	st.WithSuggester(suggest.New())
	sc := New(Config{SourceDir: src, ThreadDir: threads, Workers: 3}, st, suggest.New())
	return sc, src, threads, data
}

func TestIncrementalScan(t *testing.T) {
	sc, src, _, _ := newScannerFixture(t)

	first, err := sc.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(first.ChangedFiles) != 1 || first.FindingsAdded != 1 {
		t.Fatalf("unexpected first scan: %+v", first)
	}

	// Nothing changed: second scan is a no-op.
	second, err := sc.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(second.ChangedFiles) != 0 || second.FindingsAdded != 0 {
		t.Fatalf("expected no-op scan, got %+v", second)
	}

	// Touch only one source file: only it is reported changed.
	writeFile(t, filepath.Join(src, "a.go"), "package a\nfunc A() { println(1) }\n")
	// mtime granularity on some filesystems is coarse; hash comparison is
	// content-based so the change is still detected deterministically.
	third, err := sc.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(third.ChangedFiles) != 1 || third.ChangedFiles[0] != "a.go" {
		t.Fatalf("expected only a.go changed, got %+v", third.ChangedFiles)
	}
}

func TestScanMarksDeletedFileStale(t *testing.T) {
	sc, src, _, _ := newScannerFixture(t)
	if _, err := sc.Scan(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(src, "a.go")); err != nil {
		t.Fatal(err)
	}
	report, err := sc.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(report.DeletedFiles) != 1 || report.FindingsStale != 1 {
		t.Fatalf("expected stale finding for deleted file, got %+v", report)
	}
}

func TestConcurrentScansDoNotCorrupt(t *testing.T) {
	sc, _, _, _ := newScannerFixture(t)
	errs := make(chan error, 8)
	for range 8 {
		go func() {
			_, err := sc.Scan()
			errs <- err
		}()
	}
	for range 8 {
		select {
		case err := <-errs:
			if err != nil {
				t.Fatalf("concurrent scan failed: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("concurrent scans timed out")
		}
	}
	findings, _ := sc.store.Snapshot()
	if len(findings) != 1 || len(findings[0].Sources) != 1 {
		t.Fatalf("concurrent scans duplicated data: %+v", findings)
	}
}
