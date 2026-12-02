package retro

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "retrospective.json")
	store, err := OpenFileStoreWithClock(path, func() time.Time { return testNow })
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return NewService(store, func() time.Time { return testNow }), path
}

func hypothesisFrom(t *testing.T, state State, id string) Hypothesis {
	t.Helper()
	for _, item := range state.Hypotheses {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("hypothesis %s not found", id)
	return Hypothesis{}
}

func timelineFrom(t *testing.T, state State, id string) TimelineEvent {
	t.Helper()
	for _, item := range state.Timeline {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("timeline %s not found", id)
	return TimelineEvent{}
}

func actionFrom(t *testing.T, state State, id string) ActionItem {
	t.Helper()
	for _, item := range state.Actions {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("action %s not found", id)
	return ActionItem{}
}

func TestNewEvidenceReopensOnlyRelatedApprovedParagraphs(t *testing.T) {
	service, _ := newTestService(t)
	before := service.State()
	h1Before := hypothesisFrom(t, before, "H1")
	h2Before := hypothesisFrom(t, before, "H2")
	t1Before := timelineFrom(t, before, "T1")
	t4Before := timelineFrom(t, before, "T4")
	if h1Before.Review.Status != ReviewApproved || t4Before.Review.Status != ReviewApproved {
		t.Fatal("seed prerequisites must be approved")
	}

	result, err := service.AddEvidence(EvidenceInput{
		Title: "受控回放复现连接池等待", Detail: "并发调高后连接等待明显抬升。",
		Source: "replay", SourceVersion: 1, ObservedAt: "2026-12-03T09:00:00+08:00",
		Supports: []string{"H1"}, TimelineRefs: []string{"T1", "T4"},
		AffectedNodes: []string{"payment-api", "payment-db"},
	})
	if err != nil {
		t.Fatalf("add evidence: %v", err)
	}
	if len(result.Reopened) != 2 {
		t.Fatalf("want 2 reopened targets, got %#v", result.Reopened)
	}
	after := result.State
	h1After := hypothesisFrom(t, after, "H1")
	h2After := hypothesisFrom(t, after, "H2")
	t1After := timelineFrom(t, after, "T1")
	t4After := timelineFrom(t, after, "T4")

	if h1After.Review.Status != ReviewReopened || h1After.Version != h1Before.Version+1 {
		t.Fatalf("H1 should be reopened with a new version: %#v", h1After.Review)
	}
	if h1After.Statement != h1Before.Statement || h1After.Confidence != h1Before.Confidence {
		t.Fatal("approved hypothesis content was silently rewritten")
	}
	if t4After.Review.Status != ReviewReopened {
		t.Fatal("related approved timeline item was not reopened")
	}
	if t1After.Review.Status != ReviewDraft || t1After.Version != t1Before.Version {
		t.Fatal("unapproved timeline item should not be reopened")
	}
	if h2After.Review.Status != h2Before.Review.Status || h2After.Statement != h2Before.Statement {
		t.Fatal("unrelated hypothesis changed")
	}
	if len(after.Approvals) != len(before.Approvals) {
		t.Fatal("approval history must survive reopening")
	}
	if h1After.Review.ApprovedBy != h1Before.Review.ApprovedBy ||
		h1After.Review.ApprovedAt != h1Before.Review.ApprovedAt {
		t.Fatal("previous approval metadata was lost")
	}
}

func TestStaleSourceVersionIsArchivedWithoutImpactRecalculation(t *testing.T) {
	service, _ := newTestService(t)
	before := service.State()
	result, err := service.AddEvidence(EvidenceInput{
		Title: "旧指标快照", Detail: "历史版本。", Source: "metrics", SourceVersion: 117,
		AffectedNodes: []string{"ledger-service"},
	})
	if err != nil {
		t.Fatalf("add stale evidence: %v", err)
	}
	if result.Evidence.Status != EvidenceStale {
		t.Fatalf("want stale evidence, got %s", result.Evidence.Status)
	}
	if result.AffectedChanged {
		t.Fatal("stale source version must not recalculate affected nodes")
	}
	if !reflect.DeepEqual(before.AffectedNodes, result.State.AffectedNodes) {
		t.Fatal("affected nodes changed for a stale source version")
	}
	if len(result.Warnings) == 0 {
		t.Fatal("stale evidence should expose a warning")
	}
}

func TestSameSourceVersionWithDifferentNodesReturnsItemizedConflict(t *testing.T) {
	service, _ := newTestService(t)
	before := service.State()
	_, err := service.AddEvidence(EvidenceInput{
		Title: "同版本冲突", Detail: "节点声明不一致。", Source: "metrics", SourceVersion: 118,
		AffectedNodes: []string{"ledger-service"},
	})
	var conflict *ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("want conflict error, got %v", err)
	}
	if conflict.Conflicts[0].Kind != "source" || len(conflict.Conflicts[0].Fields) < 2 {
		t.Fatalf("want itemized source fields, got %#v", conflict.Conflicts)
	}
	if after := service.State(); after.Revision != before.Revision {
		t.Fatal("conflicting evidence must not mutate state")
	}
}

func TestConcurrentEditsReportEachItemAndRespectApprovalLock(t *testing.T) {
	service, _ := newTestService(t)
	before := service.State()
	h1Before := hypothesisFrom(t, before, "H1")
	a1Before := actionFrom(t, before, "A1")
	request := EditRequest{Updates: []ItemUpdate{
		{Kind: "hypothesis", ID: "H1", ExpectedVersion: 1, Fields: map[string]string{"statement": "旧页面提交"}},
		{Kind: "action", ID: "A1", ExpectedVersion: 1, Fields: map[string]string{"status": "已完成"}},
	}}
	_, err := service.ApplyEdits(request)
	var conflict *ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("want stale conflict, got %v", err)
	}
	if len(conflict.Conflicts) != 2 {
		t.Fatalf("want two item conflicts, got %#v", conflict.Conflicts)
	}
	for _, item := range conflict.Conflicts {
		if len(item.Fields) < 2 {
			t.Fatalf("conflict should expose field values for %s: %#v", item.ID, item.Fields)
		}
	}

	request.Updates[0].ExpectedVersion = h1Before.Version
	request.Updates[1].ExpectedVersion = a1Before.Version
	_, err = service.ApplyEdits(request)
	if !errors.As(err, &conflict) {
		t.Fatalf("want approval lock conflict, got %v", err)
	}
	if len(conflict.Conflicts) != 2 {
		t.Fatalf("want approval conflicts for both items, got %#v", conflict.Conflicts)
	}

	if _, err := service.Reopen(ReopenInput{Kind: "hypothesis", ID: "H1", ExpectedVersion: h1Before.Version, Reason: "验证批准锁"}); err != nil {
		t.Fatalf("reopen H1: %v", err)
	}
	if _, err := service.Reopen(ReopenInput{Kind: "action", ID: "A1", ExpectedVersion: a1Before.Version, Reason: "验证批准锁"}); err != nil {
		t.Fatalf("reopen A1: %v", err)
	}
	reopened := service.State()
	h1Reopened := hypothesisFrom(t, reopened, "H1")
	a1Reopened := actionFrom(t, reopened, "A1")
	request.Updates[0].ExpectedVersion = h1Reopened.Version
	request.Updates[1].ExpectedVersion = a1Reopened.Version
	result, err := service.ApplyEdits(request)
	if err != nil {
		t.Fatalf("edit reopened items: %v", err)
	}
	if len(result.Updated) != 2 {
		t.Fatalf("want two updated items, got %#v", result.Updated)
	}
	if got := hypothesisFrom(t, result.State, "H1"); got.Statement != "旧页面提交" {
		t.Fatalf("hypothesis edit not applied: %q", got.Statement)
	}
	if got := actionFrom(t, result.State, "A1"); got.Status != "已完成" {
		t.Fatalf("action edit not applied: %q", got.Status)
	}
	if len(result.State.Approvals) != len(before.Approvals) {
		t.Fatal("approval snapshots must remain after reopen and edit")
	}
}

func TestNewSourceVersionRecalculatesDependentNodes(t *testing.T) {
	service, _ := newTestService(t)
	result, err := service.AddEvidence(EvidenceInput{
		Title: "账务节点高延迟", Detail: "确认账务服务受本次故障直接影响。",
		Source: "runtime", SourceVersion: 2, AffectedNodes: []string{"ledger-service"},
	})
	if err != nil {
		t.Fatalf("add evidence: %v", err)
	}
	if !result.AffectedChanged {
		t.Fatal("new source version should recalculate affected nodes")
	}
	var billing AffectedNode
	for _, item := range result.State.AffectedNodes {
		if item.NodeID == "billing-worker" {
			billing = item
		}
	}
	if billing.NodeID == "" || billing.Depth != 1 {
		t.Fatalf("billing-worker should be propagated at depth 1: %#v", billing)
	}
	if billing.SourceVersions["runtime"] != 2 {
		t.Fatalf("propagated node lost source provenance: %#v", billing.SourceVersions)
	}
}

func TestMockSummaryIsLocalAndPersisted(t *testing.T) {
	service, path := newTestService(t)
	summary, state, err := service.GenerateMockSummary()
	if err != nil {
		t.Fatalf("generate mock: %v", err)
	}
	if summary.Source != "local-mock-v1" || len(summary.SuggestedActions) == 0 {
		t.Fatalf("unexpected mock output: %#v", summary)
	}
	if state.Mock == nil || state.Mock.Source != "local-mock-v1" {
		t.Fatal("mock summary was not stored in state")
	}
	reloaded, err := OpenFileStoreWithClock(path, func() time.Time { return testNow })
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	if reloaded.Snapshot().Mock == nil {
		t.Fatal("mock summary was not persisted to JSON")
	}
}

func TestMutationsPersistToJSON(t *testing.T) {
	service, path := newTestService(t)
	if _, err := service.AddEvidence(EvidenceInput{
		Title: "持久化证据", Detail: "写入后重新读取。", Source: "runtime", SourceVersion: 1,
		AffectedNodes: []string{"payment-api"},
	}); err != nil {
		t.Fatalf("add evidence: %v", err)
	}
	reloaded, err := OpenFileStoreWithClock(path, func() time.Time { return testNow })
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	state := reloaded.Snapshot()
	if len(state.Evidence) != 6 || state.Evidence[5].Title != "持久化证据" {
		t.Fatalf("evidence was not persisted: %#v", state.Evidence)
	}
	if len(state.Approvals) != 4 {
		t.Fatal("approved conclusions, owners and actions were not persisted")
	}
}
