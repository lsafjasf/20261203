package service

import (
	"errors"
	"testing"

	"storycards/internal/domain"
)

func strPtr(s string) *string { return &s }

func buildCard(t *testing.T, svc *Service) *domain.StoryCard {
	t.Helper()
	acs := []domain.AcceptanceCriteria{
		{ID: "ac1", Text: "条件一", Priority: "P1"},
		{ID: "ac2", Text: "条件二", Priority: "P2"},
	}
	if _, _, err := svc.IngestIssue(sampleVersion("问题", "王芳", acs...), "ISSUE-9", "客服"); err != nil {
		t.Fatal(err)
	}
	card, err := svc.ConvertToCard(ConvertRequest{IssueIDs: []string{"ISSUE-9"}, Owner: "周九"})
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	return card
}

func TestConfirmedOwnerCannotBeOverwrittenByDraft(t *testing.T) {
	svc := newTestService(t)
	card := buildCard(t, svc)

	// Drafts may change the owner before confirmation.
	updated, err := svc.ApplyDraft(card.ID, CardDraft{Owner: strPtr("吴十")})
	if err != nil || updated.Owner != "吴十" {
		t.Fatalf("pre-confirm draft failed: owner=%q err=%v", updated.Owner, err)
	}

	if _, err := svc.ConfirmOwner(card.ID, "吴十"); err != nil {
		t.Fatalf("confirm owner: %v", err)
	}

	// A new draft with a different owner must be rejected.
	_, err = svc.ApplyDraft(card.ID, CardDraft{Owner: strPtr("新人")})
	if !errors.Is(err, ErrOwnerLocked) {
		t.Fatalf("want ErrOwnerLocked, got %v", err)
	}

	got, _ := svc.GetCard(card.ID)
	if got.Owner != "吴十" || !got.OwnerConfirmed {
		t.Fatalf("owner was overwritten or unlocked: %+v", got)
	}

	// Re-submitting the same owner is harmless.
	again, err := svc.ApplyDraft(card.ID, CardDraft{Owner: strPtr("吴十")})
	if err != nil || again.Owner != "吴十" {
		t.Fatalf("same-owner draft should pass: owner=%q err=%v", again.Owner, err)
	}
}

func TestOnlyAffectedScenariosRecompute(t *testing.T) {
	svc := newTestService(t)
	card := buildCard(t, svc)

	before := map[string]domain.Scenario{}
	for _, sc := range card.Scenarios {
		before[sc.ACID] = sc
	}

	// Add one new AC; existing scenarios must keep version 1 and stay untouched.
	updated, err := svc.ApplyDraft(card.ID, CardDraft{
		Acceptance: []domain.AcceptanceCriteria{{ID: "ac3", Text: "条件三", Priority: "P3"}},
	})
	if err != nil {
		t.Fatalf("add ac: %v", err)
	}
	if len(updated.Scenarios) != 3 {
		t.Fatalf("want 3 scenarios, got %d", len(updated.Scenarios))
	}
	for _, sc := range updated.Scenarios {
		if sc.ACID == "ac3" {
			if sc.Version != 1 || sc.Recomputed {
				t.Fatalf("new scenario should start at v1: %+v", sc)
			}
			continue
		}
		old := before[sc.ACID]
		if sc.Version != old.Version || sc.Recomputed {
			t.Fatalf("unaffected scenario %s changed: old=v%d new=v%d", sc.ACID, old.Version, sc.Version)
		}
	}

	// Replace ac1 text with full replacement; only ac1's scenario should bump.
	replaced, err := svc.ApplyDraft(card.ID, CardDraft{
		ReplaceAC: true,
		Acceptance: []domain.AcceptanceCriteria{
			{ID: "ac1", Text: "条件一（修订）", Priority: "P1"},
			{ID: "ac2", Text: "条件二", Priority: "P2"},
			{ID: "ac3", Text: "条件三", Priority: "P3"},
		},
	})
	if err != nil {
		t.Fatalf("replace ac: %v", err)
	}
	for _, sc := range replaced.Scenarios {
		switch sc.ACID {
		case "ac1":
			if sc.Version != 2 || !sc.Recomputed {
				t.Fatalf("changed AC scenario must recompute to v2: %+v", sc)
			}
		default:
			if sc.Version != 1 || sc.Recomputed {
				t.Fatalf("unchanged scenario %s must stay v1: %+v", sc.ACID, sc)
			}
		}
	}
}

func TestSplitMergedCardAndKeepTraceability(t *testing.T) {
	svc := newTestService(t)
	card := buildCard(t, svc)

	results, err := svc.Split(card.ID, SplitRequest{Groups: [][]string{{}, {"ac2"}}})
	if err != nil {
		t.Fatalf("split: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("want parent + child, got %d", len(results))
	}
	parent, child := results[0], results[1]
	if len(parent.Acceptance) != 1 || parent.Acceptance[0].ID != "ac1" {
		t.Fatalf("parent should keep ac1, got %+v", parent.Acceptance)
	}
	if len(child.Acceptance) != 1 || child.Acceptance[0].ID != "ac2" {
		t.Fatalf("child should carry ac2, got %+v", child.Acceptance)
	}
	if child.ParentCardID != parent.ID {
		t.Fatalf("child must trace parent: %+v", child)
	}
	if len(child.Sources) != len(parent.Sources) || child.Sources[0].IssueID != "ISSUE-9" {
		t.Fatalf("sources must be preserved on split: %+v", child.Sources)
	}

	if _, err := svc.Split(parent.ID, SplitRequest{Groups: [][]string{{}, {"ac1", "ac1"}}}); err == nil {
		t.Fatal("duplicated AC ids in split groups must be rejected")
	}
}
