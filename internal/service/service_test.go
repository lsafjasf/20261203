package service

import (
	"testing"
	"time"

	"storycards/internal/domain"
	"storycards/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	svc := New(st, t.TempDir())
	clock := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	svc.SetClock(func() time.Time {
		clock = clock.Add(time.Minute)
		return clock
	})
	return svc
}

func sampleVersion(title, reporter string, acs ...domain.AcceptanceCriteria) domain.IssueVersion {
	return domain.IssueVersion{
		Title:       title,
		Description: "desc of " + title,
		Reporter:    reporter,
		Acceptance:  acs,
	}
}

func TestIngestMergesVersionsByStableID(t *testing.T) {
	svc := newTestService(t)
	ac := domain.AcceptanceCriteria{ID: "ac1", Text: "条件一", Priority: "P1"}

	first, created, err := svc.IngestIssue(sampleVersion("标题", "王芳", ac), "ISSUE-1", "客服")
	if err != nil || !created {
		t.Fatalf("first ingest: created=%v err=%v", created, err)
	}
	if first.LatestVersion != 1 || len(first.History) != 1 {
		t.Fatalf("want initial v1, got %d / %d history", first.LatestVersion, len(first.History))
	}

	// Identical content merges without a new version.
	again, created, err := svc.IngestIssue(sampleVersion("标题", "王芳", ac), "ISSUE-1", "客服")
	if err != nil || created {
		t.Fatalf("identical ingest: created=%v err=%v", created, err)
	}
	if again.LatestVersion != 1 || len(again.History) != 1 {
		t.Fatalf("identical content must not create a version, got v%d / %d", again.LatestVersion, len(again.History))
	}

	// Changed content under the same stable ID becomes the next version.
	changed := sampleVersion("标题-修订", "王芳", ac)
	merged, _, err := svc.IngestIssue(changed, "ISSUE-1", "客服")
	if err != nil {
		t.Fatalf("changed ingest: %v", err)
	}
	if merged.LatestVersion != 2 || len(merged.History) != 2 {
		t.Fatalf("want v2 with 2 history entries, got v%d / %d", merged.LatestVersion, len(merged.History))
	}
	if merged.Current.Source.IssueID != "ISSUE-1" || merged.Current.Source.Version != 2 {
		t.Fatalf("source not attached to version: %+v", merged.Current.Source)
	}

	issues, err := svc.ListIssues()
	if err != nil || len(issues) != 1 {
		t.Fatalf("want exactly one merged issue, got %d (err=%v)", len(issues), err)
	}
}

func TestConvertPreservesSourceAcceptanceAndOwner(t *testing.T) {
	svc := newTestService(t)
	ac1 := domain.AcceptanceCriteria{ID: "ac1", Text: "条件一", Priority: "P1"}
	ac2 := domain.AcceptanceCriteria{ID: "ac2", Text: "条件二", Priority: "P2"}
	acDup := domain.AcceptanceCriteria{ID: "ac2", Text: "条件二", Priority: "P2"}

	if _, _, err := svc.IngestIssue(sampleVersion("相似问题A", "王芳", ac1, ac2), "ISSUE-1", "客服"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.IngestIssue(sampleVersion("相似问题B", "李强", acDup), "ISSUE-2", "反馈群"); err != nil {
		t.Fatal(err)
	}

	card, err := svc.ConvertToCard(ConvertRequest{
		IssueIDs: []string{"ISSUE-1", "ISSUE-2"},
		RoleID:   "role_end_user",
		Goal:     "作为终端用户，希望顺利登录",
		Owner:    "陈晨",
	})
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if len(card.Sources) != 2 {
		t.Fatalf("sources not preserved: %+v", card.Sources)
	}
	if card.Sources[0].IssueID != "ISSUE-1" || card.Sources[1].IssueID != "ISSUE-2" {
		t.Fatalf("source issue ids wrong: %+v", card.Sources)
	}
	if len(card.Acceptance) != 2 {
		t.Fatalf("duplicate AC should merge, got %d criteria", len(card.Acceptance))
	}
	if len(card.Scenarios) != 2 {
		t.Fatalf("each AC needs a scenario, got %d", len(card.Scenarios))
	}
	if card.Owner != "陈晨" || card.OwnerConfirmed {
		t.Fatalf("owner draft wrong: %+v", card)
	}

	conflicts, err := svc.ListConflicts(card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) == 0 {
		t.Fatal("reporter/title differences must produce conflict records")
	}
	questions, err := svc.ListOpenQuestions(card.ID)
	if err != nil || len(questions) == 0 {
		t.Fatalf("conflicts must raise open questions, got %d err=%v", len(questions), err)
	}
}
