package store

import (
	"errors"
	"testing"

	"errortexts/internal/domain"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if _, err := st.CreateProcess("refund", "退款流程", ""); err != nil {
		t.Fatalf("create process: %v", err)
	}
	if _, err := st.CreateErrorCode("E1001", "支付超时"); err != nil {
		t.Fatalf("create error code: %v", err)
	}
	return st
}

func sampleEntry(locale string) EntryInput {
	return EntryInput{
		ErrorCode: "E1001", ProcessID: "refund", ProcessVersion: 1,
		Locale: locale, Title: "标题", Message: "正文",
		SupportTicket: "SUP-1",
		Recovery:      []domain.RecoveryAction{{ID: "r1", Label: "重试"}},
	}
}

func TestLocaleChain(t *testing.T) {
	chain := domain.LocaleChain("zh-CN")
	want := []string{"zh-CN", "zh", "en"}
	if len(chain) != len(want) {
		t.Fatalf("chain = %v, want %v", chain, want)
	}
	for i := range want {
		if chain[i] != want[i] {
			t.Fatalf("chain[%d] = %q, want %q", i, chain[i], want[i])
		}
	}
}

func TestFallbackStaysWithinSameProcessVersion(t *testing.T) {
	st := newTestStore(t)

	en, err := st.CreateEntry(sampleEntry("en"))
	if err != nil {
		t.Fatalf("create en entry: %v", err)
	}
	if _, err := st.Publish(en.ID, "tester"); err != nil {
		t.Fatalf("publish: %v", err)
	}

	// Requesting zh-CN falls back to en-US, but only on the same version v1.
	result, chain, err := st.Resolve("E1001", "refund", 1, "zh-CN")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if result.ResolvedLocale != "en" || !result.FallbackUsed {
		t.Fatalf("unexpected resolve result: %+v (chain %v)", result, chain)
	}

	// Release process v2. No same-version published copy exists, so fallback
	// must fail rather than mixing in the v1 English copy.
	if _, err := st.UpdateProcess("refund", "退款流程", "", "规则变更"); err != nil {
		t.Fatalf("update process: %v", err)
	}
	if _, _, err := st.Resolve("E1001", "refund", 2, "zh-CN"); !errors.Is(err, ErrNoSameVersion) {
		t.Fatalf("expected ErrNoSameVersion, got %v", err)
	}
}

func TestProcessUpdateFlagsEntriesForReview(t *testing.T) {
	st := newTestStore(t)
	entry, err := st.CreateEntry(sampleEntry("zh-CN"))
	if err != nil {
		t.Fatalf("create entry: %v", err)
	}
	if _, err := st.Publish(entry.ID, "tester"); err != nil {
		t.Fatalf("publish: %v", err)
	}
	process, err := st.UpdateProcess("refund", "退款流程", "", "新增审核节点")
	if err != nil {
		t.Fatalf("update process: %v", err)
	}
	if process.Version != 2 {
		t.Fatalf("new version = %d, want 2", process.Version)
	}
	queue := st.ReviewQueue("refund")
	if len(queue) != 1 || !queue[0].NeedsReview || queue[0].ProcessVersion != 1 {
		t.Fatalf("review queue = %+v", queue)
	}

	// Porting creates a v2 draft and leaves the published v1 entry intact.
	ported, err := st.PortToVersion(entry.ID, 2, "reviewer")
	if err != nil {
		t.Fatalf("port: %v", err)
	}
	if ported.ProcessVersion != 2 || ported.Status != domain.StatusDraft {
		t.Fatalf("ported entry = %+v", ported)
	}
	old, err := st.GetEntry(entry.ID)
	if err != nil || old.Status != domain.StatusPublished {
		t.Fatalf("original published entry mutated: %+v err=%v", old, err)
	}
}

func TestBatchSkipsManualOverridesAndPreservesHistory(t *testing.T) {
	st := newTestStore(t)
	manual, err := st.CreateEntry(sampleEntry("zh-CN"))
	if err != nil {
		t.Fatalf("create manual entry: %v", err)
	}
	auto, err := st.CreateEntry(sampleEntry("en"))
	if err != nil {
		t.Fatalf("create auto entry: %v", err)
	}

	// A human edits one entry, which must set the protection flag.
	manualInput := sampleEntry("zh-CN")
	manualInput.Title = "人工调整后的标题"
	if _, err := st.ManualUpdate(manual.ID, manualInput, "human"); err != nil {
		t.Fatalf("manual update: %v", err)
	}

	batch := BatchInput{
		ErrorCode: "E1001", ProcessID: "refund", ProcessVersion: 1,
		Reason: "统一措辞",
	}
	batch.Patch.Title = "批量标题"
	result, err := st.BatchUpdate(batch)
	if err != nil {
		t.Fatalf("batch: %v", err)
	}
	if len(result.Updated) != 1 || result.Updated[0] != auto.ID {
		t.Fatalf("updated = %v", result.Updated)
	}
	if len(result.SkippedManual) != 1 || result.SkippedManual[0] != manual.ID {
		t.Fatalf("skipped = %v", result.SkippedManual)
	}

	unchanged, err := st.GetEntry(manual.ID)
	if err != nil {
		t.Fatalf("get manual: %v", err)
	}
	if unchanged.Title != "人工调整后的标题" {
		t.Fatalf("manual entry was overwritten: %q", unchanged.Title)
	}

	// Every state change leaves an immutable historical revision.
	updated, _ := st.GetEntry(auto.ID)
	if len(updated.History) < 2 {
		t.Fatalf("history not retained: %+v", updated.History)
	}
}

func TestPersistenceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := st.CreateProcess("refund", "退款", ""); err != nil {
		t.Fatalf("process: %v", err)
	}
	if _, err := st.CreateErrorCode("E1", "错误"); err != nil {
		t.Fatalf("code: %v", err)
	}
	entry, err := st.CreateEntry(EntryInput{
		ErrorCode: "E1", ProcessID: "refund", ProcessVersion: 1,
		Locale: "zh-CN", Title: "t", Message: "m",
		SupportTicket: "T-9",
	})
	if err != nil {
		t.Fatalf("entry: %v", err)
	}
	if _, err := st.Publish(entry.ID, "tester"); err != nil {
		t.Fatalf("publish: %v", err)
	}

	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if len(reopened.Entries) != 1 || reopened.Entries[0].SupportTicket != "T-9" {
		t.Fatalf("entries not persisted: %+v", reopened.Entries)
	}
	if len(reopened.Changelog) != 2 {
		t.Fatalf("changelog not persisted: %+v", reopened.Changelog)
	}
}
