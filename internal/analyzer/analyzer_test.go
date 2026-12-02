package analyzer

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"codesum/internal/store"
)

func git(t *testing.T, repo string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func writeFile(t *testing.T, repo, name, content string) {
	t.Helper()
	path := filepath.Join(repo, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	git(t, repo, "init", "-q", "-b", "main")
	git(t, repo, "config", "user.email", "test@example.com")
	git(t, repo, "config", "user.name", "Test User")
	return repo
}

func analyze(t *testing.T, repo, data, rev string) *Result {
	t.Helper()
	st, state, err := store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	result, err := New(repo, data, st, state).Analyze(rev)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestAnalyzeStableIdentityRenameSplitIdempotentPartial(t *testing.T) {
	repo := newRepo(t)
	data := filepath.Join(t.TempDir(), "data")

	writeFile(t, repo, "pkg/math.go", "package math\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n")
	writeFile(t, repo, "README.md", "# demo\n")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "initial")
	first := analyze(t, repo, data, "HEAD")
	if first.Duplicate || first.SummariesSaved != 2 {
		t.Fatalf("initial analysis = %+v", first)
	}

	// Second commit modifies one file.
	writeFile(t, repo, "pkg/math.go", "package math\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n\nfunc Sub(a, b int) int {\n\treturn a - b\n}\n")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "modify")
	analyze(t, repo, data, "HEAD")

	st, state, err := store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	mathID := state.PathIndex["pkg/math.go"]
	summary, err := st.LoadSummary(mathID)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Revisions != 2 || len(summary.Symbols) != 2 {
		t.Fatalf("revision/symbols = %+v", summary)
	}
	if len(summary.SymbolChanges) != 1 || summary.SymbolChanges[0].Change != "added" {
		t.Fatalf("baseline symbol changes = %+v", summary.SymbolChanges)
	}

	// Rename keeps the original identity.
	git(t, repo, "mv", "pkg/math.go", "pkg/calc.go")
	writeFile(t, repo, "pkg/calc.go", "package math\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n\nfunc Sub(a, b int) int {\n\treturn a - b\n}\n\nfunc Mul(a, b int) int {\n\treturn a * b\n}\n")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "rename")
	analyze(t, repo, data, "HEAD")
	_, state, err = store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := state.PathIndex["pkg/calc.go"]; got != mathID {
		t.Fatalf("rename changed identity: %s != %s", got, mathID)
	}
	if _, ok := state.PathIndex["pkg/math.go"]; ok {
		t.Fatal("old path index must be removed after rename")
	}

	// Split: delete calc.go and create two overlapping files; both new
	// identities must reference the original id via OriginID.
	git(t, repo, "rm", "-q", "pkg/calc.go")
	writeFile(t, repo, "pkg/add.go",
		"package math\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n\nfunc Sub(a, b int) int {\n\treturn a - b\n}\n")
	writeFile(t, repo, "pkg/mul.go",
		"package math\n\nfunc Mul(a, b int) int {\n\treturn a * b\n}\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n\nfunc Sub(a, b int) int {\n\treturn a - b\n}\n")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "split")
	split := analyze(t, repo, data, "HEAD")
	_, state, err = store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	splitTypes := map[string]bool{}
	for _, diff := range split.Diffs {
		splitTypes[diff.ChangeType] = true
	}
	if !splitTypes["split"] {
		t.Fatalf("split children must be labeled split, got %+v", split.Diffs)
	}
	for _, path := range []string{"pkg/add.go", "pkg/mul.go"} {
		id := state.PathIndex[path]
		record := state.Files[id]
		if record.OriginID != mathID {
			t.Fatalf("%s origin = %q, want %s", path, record.OriginID, mathID)
		}
	}

	// Partial failure: an unparsable Go file must not erase prior results.
	completedBefore, _ := st.ListSummaries()
	writeFile(t, repo, "pkg/broken.go", "package math\nfunc Broken(")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "broken")
	failed := analyze(t, repo, data, "HEAD")
	if !failed.PartialFailure || len(failed.Failures) != 1 {
		t.Fatalf("expected one failure, got %+v", failed)
	}
	completedAfter, err := st.ListSummaries()
	if err != nil {
		t.Fatal(err)
	}
	if len(completedAfter) < len(completedBefore) {
		t.Fatal("partial failure removed completed summaries")
	}

	// Duplicate submission: re-analyze an already known commit.
	dup := analyze(t, repo, data, first.SHA)
	if !dup.Duplicate {
		t.Fatal("known commit must be reported as duplicate")
	}
	_, state, err = store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	if state.DuplicateHits != 1 || state.AnalyzeCount != 5 || state.SummaryCount != 6 {
		t.Fatalf("counters after duplicate = %+v", state)
	}

	// Mock insights are always local and deterministic across re-reads.
	one, err := st.LoadSummary(state.PathIndex["pkg/add.go"])
	if err != nil {
		t.Fatal(err)
	}
	if one.Mock.Source != "local-mock:v1" || len(one.Mock.AffectedModules) == 0 {
		t.Fatalf("mock insight = %+v", one.Mock)
	}
	if one.Mock.Purpose == "" {
		t.Fatal("mock purpose must be generated")
	}
}
