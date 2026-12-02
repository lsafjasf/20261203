package service

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"appealguard/internal/domain"
	"appealguard/internal/moderation"
	"appealguard/internal/store"
)

func rulesSeed(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "data", "rules.json"))
	if err != nil {
		t.Fatalf("read rules seed: %v", err)
	}
	return data
}

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.New(dir, rulesSeed(t))
	if err != nil {
		t.Fatalf("store new: %v", err)
	}
	svc := New(st, moderation.New())
	if err := svc.SeedIfEmpty(false); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return svc, dir
}

func findPendingAppeal(t *testing.T, svc *Service) *domain.Appeal {
	t.Helper()
	appeals, err := svc.ListAppeals()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range appeals {
		if a.Status == domain.AppealPending {
			return a
		}
	}
	t.Fatal("no pending appeal in seed")
	return nil
}

func TestSeedBindsOutputsAppealsAndScopedRevocation(t *testing.T) {
	svc, _ := newTestService(t)
	outputs, err := svc.ListOutputs()
	if err != nil {
		t.Fatal(err)
	}
	if len(outputs) != 4 {
		t.Fatalf("seed outputs = %d, want 4", len(outputs))
	}
	view, err := svc.RulesView()
	if err != nil {
		t.Fatal(err)
	}
	if view.ActiveVersion != "rv-2026.11.15" {
		t.Fatalf("active version = %s", view.ActiveVersion)
	}
	if _, ok := view.Revocations["R-MISINFO-001"]; !ok {
		t.Fatal("seed approved appeal should revoke R-MISINFO-001")
	}
	for _, r := range view.EffectiveRules {
		if r.ID == "R-MISINFO-001" {
			t.Fatal("revoked rule must not be effective")
		}
	}
	appeals, _ := svc.ListAppeals()
	var approved *domain.Appeal
	var pending *domain.Appeal
	for _, a := range appeals {
		switch a.Status {
		case domain.AppealApproved:
			approved = a
		case domain.AppealPending:
			pending = a
		}
	}
	if approved == nil || approved.FinalDecision == nil {
		t.Fatal("seed should contain one approved appeal with final decision")
	}
	if approved.FinalDecision.Reviewer != "rev-wang" || len(approved.History) != 1 {
		t.Fatalf("unexpected seeded decision: %+v", approved.FinalDecision)
	}
	if len(approved.FinalDecision.ScopeRuleIDs) != 1 || approved.FinalDecision.ScopeRuleIDs[0] != "R-MISINFO-001" {
		t.Fatalf("seed approval scope must be only R-MISINFO-001: %v", approved.FinalDecision.ScopeRuleIDs)
	}
	if pending == nil || len(pending.Revisions) != 3 {
		t.Fatalf("seed pending appeal should revise 3 fragments, got %+v", pending)
	}
	if pending.RuleVersion != "rv-2026.11.15" || len(pending.Bindings) != 3 {
		t.Fatalf("pending appeal must bind v2 and 3 hits: %s %d", pending.RuleVersion, len(pending.Bindings))
	}
}

func TestCreateAppealAcceptsOnlyBoundAffectedParts(t *testing.T) {
	svc, _ := newTestService(t)
	out, err := svc.CreateOutput(CreateOutputRequest{
		ContentID: "unit-1", Author: "tester",
		Text: "你这个废物，我要弄你的枪支信息。",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Hits) < 2 {
		t.Fatalf("expected abuse+violence hits, got %d", len(out.Hits))
	}
	first := out.Hits[0]

	// Happy path: submit only the first affected fragment.
	appeal, err := svc.CreateAppeal(CreateAppealRequest{
		OriginalOutputID: out.ID, Appellant: "tester", Reason: "语境误伤",
		Edits: []EditInput{{FragmentID: first.ID, Original: first.Text, Revised: "理性表达"}},
	})
	if err != nil {
		t.Fatalf("create appeal: %v", err)
	}
	if appeal.RuleVersion != out.RuleVersion {
		t.Fatal("appeal must bind output rule version")
	}
	if len(appeal.Bindings) != len(out.Hits) {
		t.Fatal("appeal must bind every hit fragment of the output")
	}
	if len(appeal.Revisions) != 1 || appeal.Revisions[0].FragmentID != first.ID {
		t.Fatalf("only submitted affected part expected: %+v", appeal.Revisions)
	}
	if !strings.Contains(appeal.ReconstructedText, "理性表达") {
		t.Fatal("reconstructed text must contain revision")
	}

	badCases := []struct {
		name string
		req  CreateAppealRequest
		want error
	}{
		{"no edits", CreateAppealRequest{OriginalOutputID: out.ID, Edits: nil}, domain.ErrBadRequest},
		{"unknown fragment", CreateAppealRequest{OriginalOutputID: out.ID, Edits: []EditInput{{FragmentID: "HIT-NOPE", Revised: "x"}}}, domain.ErrBadRequest},
		{"unchanged fragment", CreateAppealRequest{OriginalOutputID: out.ID, Edits: []EditInput{{FragmentID: first.ID, Original: first.Text, Revised: first.Text}}}, domain.ErrBadRequest},
		{"original mismatch", CreateAppealRequest{OriginalOutputID: out.ID, Edits: []EditInput{{FragmentID: first.ID, Original: "别的", Revised: "x"}}}, domain.ErrBadRequest},
		{"duplicate fragment", CreateAppealRequest{OriginalOutputID: out.ID, Edits: []EditInput{{FragmentID: first.ID, Revised: "甲"}, {FragmentID: first.ID, Revised: "乙"}}}, domain.ErrBadRequest},
		{"missing output", CreateAppealRequest{OriginalOutputID: "OUT-MISSING", Edits: []EditInput{{FragmentID: first.ID, Revised: "x"}}}, domain.ErrNotFound},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.CreateAppeal(tc.req)
			if !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
		})
	}
}
