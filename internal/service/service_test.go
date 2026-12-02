package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"branchd/internal/domain"
	"branchd/internal/store"
)

func newTestService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	svc := New(st)
	clock := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	svc.now = func() time.Time {
		clock = clock.Add(time.Minute)
		return clock
	}
	return svc, st
}

func TestForkSnapshotAndConfigIsolation(t *testing.T) {
	svc, _ := newTestService(t)
	session, mainBranch, err := svc.CreateSession("测试会话", DefaultConfig(1))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.SendMessage(session.ID, "第一条"); err != nil {
		t.Fatal(err)
	}
	second, err := svc.SendMessage(session.ID, "第二条")
	if err != nil {
		t.Fatal(err)
	}

	fork, err := svc.ForkBranch(session.ID, ForkRequest{
		Name:      "exp",
		MessageID: second.Assistant.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, ok := svc.store.Snapshots.Find(func(s *domain.ContextSnapshot) bool {
		return s.BranchID == fork.ID
	})
	if !ok {
		t.Fatal("snapshot not persisted")
	}
	if len(snapshot.MessageIDs) != 4 {
		t.Fatalf("snapshot messages = %d, want 4", len(snapshot.MessageIDs))
	}
	if len(snapshot.RetrievalIDs) != 2 {
		t.Fatalf("snapshot retrievals = %d, want 2", len(snapshot.RetrievalIDs))
	}

	version, err := svc.UpdateSessionConfig(session.ID, DefaultConfig(0))
	if err != nil {
		t.Fatal(err)
	}
	if version != 2 {
		t.Fatalf("config version = %d, want 2", version)
	}
	refreshedMain, _ := svc.branch(mainBranch.ID)
	if refreshedMain.ModelConfig.Version != 1 {
		t.Fatal("historical branch config must not be rewritten")
	}

	latest, err := svc.ForkBranch(session.ID, ForkRequest{Name: "v2", UseLatest: true})
	if err != nil {
		t.Fatal(err)
	}
	if latest.ModelConfig.Version != 2 {
		t.Fatalf("new fork version = %d, want 2", latest.ModelConfig.Version)
	}
}

func TestSwitchReplaysSideEffectsWithoutNewCalls(t *testing.T) {
	svc, st := newTestService(t)
	session, mainBranch, err := svc.CreateSession("s", DefaultConfig(1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SendMessage(session.ID, "hello"); err != nil {
		t.Fatal(err)
	}
	fork, err := svc.ForkBranch(session.ID, ForkRequest{Name: "exp"})
	if err != nil {
		t.Fatal(err)
	}

	before := len(st.ToolCalls.All())
	result, err := svc.SwitchBranch(session.ID, fork.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.ToolCalls.All()) != before {
		t.Fatal("switch must not create new tool calls")
	}
	if len(result.ReplayedEffects) == 0 {
		t.Fatal("expected replayed side effects")
	}
	for _, effect := range result.ReplayedEffects {
		if !effect.Replayed {
			t.Fatal("side effect should be marked replayed")
		}
	}
	if result.Branch.ID != fork.ID || result.Session.ActiveBranch != fork.ID {
		t.Fatal("active branch not switched")
	}

	// Main branch remains untouched and switchable.
	if _, err := svc.SwitchBranch(session.ID, mainBranch.ID); err != nil {
		t.Fatal(err)
	}
}

func TestMergeConflictLifecycle(t *testing.T) {
	svc, st := newTestService(t)
	session, _, err := svc.CreateSession("s", DefaultConfig(1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SendMessage(session.ID, "共享配置"); err != nil {
		t.Fatal(err)
	}

	branchA, err := svc.ForkBranch(session.ID, ForkRequest{Name: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SwitchBranch(session.ID, branchA.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SendMessage(session.ID, "A 的修改", SendOptions{EffectTarget: "shared/config.json"}); err != nil {
		t.Fatal(err)
	}

	// Recreate the fork point by switching back to main before forking b.
	mainID := branchA.ParentID
	if _, err := svc.SwitchBranch(session.ID, mainID); err != nil {
		t.Fatal(err)
	}
	branchB, err := svc.ForkBranch(session.ID, ForkRequest{Name: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SwitchBranch(session.ID, branchB.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SendMessage(session.ID, "B 的修改", SendOptions{EffectTarget: "shared/config.json"}); err != nil {
		t.Fatal(err)
	}

	preview, err := svc.StartMerge(session.ID, MergeRequest{
		SourceID: branchA.ID,
		TargetID: branchB.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.BaseBranch == nil || preview.BaseBranch.ID != mainID {
		t.Fatalf("merge base = %+v, want main %s", preview.BaseBranch, mainID)
	}
	if preview.Merge.Status != "conflicted" || len(preview.Analysis.Conflicts) == 0 {
		t.Fatalf("expected conflicts, got status %s", preview.Merge.Status)
	}

	conflictsFile := filepath.Join(st.Dir, "conflicts.json")
	if data, err := os.ReadFile(conflictsFile); err != nil || len(data) < 10 {
		t.Fatalf("conflicts.json not synced: %v", err)
	}

	for _, conflict := range preview.Analysis.Conflicts {
		if _, err := svc.ResolveConflict(conflict.ID, "source", ""); err != nil {
			t.Fatal(err)
		}
	}
	merge, err := svc.CompleteMerge(preview.Merge.ID)
	if err != nil {
		t.Fatal(err)
	}
	if merge.Status != "resolved" {
		t.Fatalf("merge status = %s", merge.Status)
	}

	comparison, err := svc.CompareBranches(branchA.ID, branchB.ID)
	if err != nil {
		t.Fatal(err)
	}
	if comparison.Base == nil {
		t.Fatal("comparison must include a merge base")
	}

	data, err := svc.ExportBranch(session.ID, branchB.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Fatal("empty export")
	}
}
