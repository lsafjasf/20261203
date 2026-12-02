package diag

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testService(t *testing.T) (*Service, string) {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join(root, "main.go")
	content := strings.Join([]string{
		"package main",
		"",
		"func main() {",
		"\tvar pointer *int",
		"\tprintln(*pointer)",
		"}",
		"",
	}, "\n")
	if err := os.WriteFile(source, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(filepath.Join(root, "data"))
	if err != nil {
		t.Fatal(err)
	}
	aligner, err := NewAligner(root)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(store, aligner, LocalMock{}, CodeVersion{
		Revision: "rev-1",
		Branch:   "main",
	})
	return service, source
}

func testEnvironment(id, host string) Environment {
	return Environment{
		ID:             id,
		OS:             "linux",
		Arch:           "amd64",
		GoVersion:      "go1.24.4",
		ServiceVersion: "1.8.2",
		Host:           host,
	}
}

func TestIngestAlignsStackAndPersistsEvidenceJSON(t *testing.T) {
	service, source := testService(t)
	stack := "panic: runtime error: invalid memory address or nil pointer dereference\n" +
		"main.main()\n\t" + source + ":5 +0x1a\n"
	item, err := service.Ingest(ErrorReport{
		Message:     "runtime error: invalid memory address or nil pointer dereference",
		StackTrace:  stack,
		Environment: testEnvironment("prod-linux", "prod-01"),
		Code:        CodeVersion{Revision: "rev-1", Branch: "main"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if item.Analysis == nil || item.Analysis.Analyzer != "local-mock" {
		t.Fatalf("expected local mock analysis, got %#v", item.Analysis)
	}
	if len(item.Occurrences) != 1 {
		t.Fatalf("expected one occurrence, got %d", len(item.Occurrences))
	}
	occurrence := item.Occurrences[0]
	if occurrence.Environment.ID != "prod-linux" || occurrence.Environment.Host != "prod-01" {
		t.Fatalf("environment not preserved: %#v", occurrence.Environment)
	}
	if occurrence.Code.Revision != "rev-1" {
		t.Fatalf("code revision not preserved: %#v", occurrence.Code)
	}
	if len(occurrence.Frames) != 1 {
		t.Fatalf("expected one aligned frame, got %d", len(occurrence.Frames))
	}
	frame := occurrence.Frames[0]
	if frame.Function != "main.main" {
		t.Fatalf("function not parsed: %#v", frame)
	}
	if frame.Snippet == nil || frame.Snippet.FocusLine != 5 {
		t.Fatalf("snippet not aligned: %#v", frame.Snippet)
	}
	foundFocus := false
	for _, line := range frame.Snippet.Lines {
		if line.Focus && strings.Contains(line.Text, "println(*pointer)") {
			foundFocus = true
		}
	}
	if !foundFocus {
		t.Fatalf("focused source line not found: %#v", frame.Snippet.Lines)
	}
	if occurrence.Alignment.Engine != AlignmentEngine {
		t.Fatalf("unexpected alignment engine: %s", occurrence.Alignment.Engine)
	}

	path := filepath.Join(service.store.Dir(), "cases", item.ID+".json")
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved Case
	if err := json.Unmarshal(payload, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Occurrences[0].Environment.ID != "prod-linux" {
		t.Fatalf("json did not preserve environment: %#v", saved.Occurrences[0].Environment)
	}
}

func TestSameErrorAcrossEnvironmentsBecomesDeterministicThenFlaky(t *testing.T) {
	service, source := testService(t)
	report := ErrorReport{
		Message:     "runtime error: invalid memory address or nil pointer dereference",
		StackTrace:  "main.main()\n\t" + source + ":5\n",
		Environment: testEnvironment("prod-linux", "prod-01"),
	}
	item, err := service.Ingest(report)
	if err != nil {
		t.Fatal(err)
	}
	report.Environment = testEnvironment("prod-macos", "prod-02")
	report.Environment.OS = "darwin"
	report.Environment.Arch = "arm64"
	second, err := service.Ingest(report)
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != item.ID {
		t.Fatalf("same signature should reuse case: %s vs %s", item.ID, second.ID)
	}
	if second.Analysis.Classification != "deterministic" {
		t.Fatalf("expected deterministic, got %#v", second.Analysis)
	}
	if len(second.Environments) != 2 {
		t.Fatalf("expected two environments, got %#v", second.Environments)
	}

	second, err = service.AddAttempt(item.ID, AttemptInput{
		Name:        "same environment retry",
		Step:        "go test ./...",
		Outcome:     "passed",
		Environment: testEnvironment("prod-linux", "prod-01"),
		Code:        CodeVersion{Revision: "rev-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Analysis.Classification != "flaky" {
		t.Fatalf("pass plus failure should be flaky, got %#v", second.Analysis)
	}
	if len(second.Analysis.EnvironmentIDs) != 2 {
		t.Fatalf("cross-environment ids missing: %#v", second.Analysis.EnvironmentIDs)
	}
}

func TestPartialRetryAppendsEvidenceAndKeepsRetryDiff(t *testing.T) {
	service, _ := testService(t)
	item, err := service.Ingest(ErrorReport{
		Message:     "unexpected EOF while reading response",
		Environment: testEnvironment("prod-linux", "prod-01"),
	})
	if err != nil {
		t.Fatal(err)
	}
	first, err := service.AddAttempt(item.ID, AttemptInput{
		Name:        "baseline",
		Step:        "go test ./...",
		Outcome:     "failed",
		ErrorText:   "request ended early",
		Environment: testEnvironment("prod-linux", "prod-01"),
		Code:        CodeVersion{Revision: "rev-1"},
		Evidence: []EvidenceInput{{
			Kind:    "log",
			Summary: "baseline log",
			Content: "baseline: connection closed at byte 512",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Evidence) != 1 {
		t.Fatalf("expected one baseline evidence, got %d", len(first.Evidence))
	}
	baselineEvidenceID := first.Evidence[0].ID
	baselineAttemptID := first.Attempts[0].ID

	second, err := service.AddAttempt(item.ID, AttemptInput{
		Name:        "partial retry",
		Step:        "retry with verbose logging",
		Outcome:     "partial",
		ErrorText:   "second step failed after first step passed",
		Environment: testEnvironment("prod-linux", "prod-02"),
		Code:        CodeVersion{Revision: "rev-1"},
		RetryOf:     baselineAttemptID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Evidence) != 2 {
		t.Fatalf("partial retry should append evidence, got %d", len(second.Evidence))
	}
	if second.Evidence[0].ID != baselineEvidenceID || second.Evidence[0].Content != "baseline: connection closed at byte 512" {
		t.Fatalf("baseline evidence was overwritten: %#v", second.Evidence[0])
	}
	retry := second.Attempts[1]
	if retry.RetryDiff == nil {
		t.Fatal("expected retry diff")
	}
	if !retry.RetryDiff.OutcomeChanged || retry.RetryDiff.BaseOutcome != "failed" || retry.RetryDiff.Outcome != "partial" {
		t.Fatalf("unexpected outcome diff: %#v", retry.RetryDiff)
	}
	if len(retry.RetryDiff.EnvironmentChanges) == 0 {
		t.Fatalf("expected environment changes: %#v", retry.RetryDiff)
	}
	if retry.RetryDiff.BaseAttemptID != baselineAttemptID {
		t.Fatalf("retry baseline not preserved: %#v", retry.RetryDiff)
	}
	foundHostChange := false
	for _, change := range retry.RetryDiff.EnvironmentChanges {
		if change.Field == "host" {
			foundHostChange = change.Base == "prod-01" && change.Retry == "prod-02"
		}
	}
	if !foundHostChange {
		t.Fatalf("host change not recorded: %#v", retry.RetryDiff.EnvironmentChanges)
	}

	saved, err := service.Get(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Evidence) != 2 || saved.Evidence[0].ID != baselineEvidenceID {
		t.Fatalf("json persisted partial retry incorrectly: %#v", saved.Evidence)
	}
}

func TestCodeChangeExpiresOldAnalysisUntilReanalyzed(t *testing.T) {
	service, _ := testService(t)
	item, err := service.Ingest(ErrorReport{
		Message:     "context deadline exceeded",
		Environment: testEnvironment("prod-linux", "prod-01"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if item.Analysis == nil || item.Analysis.CodeRevision != "rev-1" {
		t.Fatalf("initial analysis revision missing: %#v", item.Analysis)
	}
	if _, err := service.SetCode(CodeUpdateInput{Revision: "rev-2", Branch: "main"}); err != nil {
		t.Fatal(err)
	}
	item, err = service.Get(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !item.Analysis.Stale || !strings.Contains(item.Analysis.StaleReason, "rev-2") {
		t.Fatalf("analysis should be stale after code change: %#v", item.Analysis)
	}
	if item.Analysis.CodeRevision != "rev-1" {
		t.Fatalf("old analysis should remain for audit: %#v", item.Analysis)
	}

	item, err = service.AddAttempt(item.ID, AttemptInput{
		Name:        "old revision retry",
		Outcome:     "failed",
		ErrorText:   "still timing out",
		Environment: testEnvironment("prod-linux", "prod-01"),
		Code:        CodeVersion{Revision: "rev-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !item.Analysis.Stale {
		t.Fatal("attempt on old revision must not revive stale analysis")
	}

	item, err = service.Reanalyze(item.ID, ReanalyzeInput{})
	if err != nil {
		t.Fatal(err)
	}
	if item.Analysis.Stale || item.Analysis.CodeRevision != "rev-2" {
		t.Fatalf("reanalysis should use current revision: %#v", item.Analysis)
	}
	if item.Analysis.Analyzer != "local-mock" || len(item.Analysis.Assertions) == 0 {
		t.Fatalf("reanalysis must include mock assertions: %#v", item.Analysis)
	}

	if _, err := service.SetCode(CodeUpdateInput{Revision: "rev-3", Branch: "main"}); err != nil {
		t.Fatal(err)
	}
	item, err = service.Get(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !item.Analysis.Stale {
		t.Fatal("new code revision should expire the rev-2 analysis")
	}
}
