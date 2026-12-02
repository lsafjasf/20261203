package service

import (
	"errors"
	"strconv"
	"sync"
	"testing"

	"appealguard/internal/domain"
	"appealguard/internal/moderation"
	"appealguard/internal/store"
)

func createSingleRuleAppeal(t *testing.T, svc *Service, text, revised string) *domain.Appeal {
	t.Helper()
	out, err := svc.CreateOutput(CreateOutputRequest{ContentID: "c-" + text, Author: "u", Text: text})
	if err != nil {
		t.Fatalf("create output: %v", err)
	}
	if len(out.Hits) != 1 {
		t.Fatalf("text %q expected 1 hit, got %d: %+v", text, len(out.Hits), out.Hits)
	}
	appeal, err := svc.CreateAppeal(CreateAppealRequest{
		OriginalOutputID: out.ID, Appellant: "u", Reason: "测试申诉",
		Edits: []EditInput{{FragmentID: out.Hits[0].ID, Original: out.Hits[0].Text, Revised: revised}},
	})
	if err != nil {
		t.Fatalf("create appeal: %v", err)
	}
	return appeal
}

func TestConcurrentDecideWithExpectedVersionYieldsOneWinner(t *testing.T) {
	svc, _ := newTestService(t)
	appeal := createSingleRuleAppeal(t, svc, "你这个废物", "你表达不满")

	const n = 24
	var wg sync.WaitGroup
	var mu sync.Mutex
	winners, versionConflicts, otherErr := 0, 0, 0
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			_, _, err := svc.Decide(appeal.ID, DecisionRequest{
				Reviewer:        "rev-" + strconv.Itoa(i),
				Verdict:         domain.VerdictApproved,
				Note:            "concurrent",
				ExpectedVersion: 1,
			})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				winners++
			case errors.Is(err, domain.ErrVersionStale):
				versionConflicts++
			default:
				otherErr++
				t.Logf("unexpected decide error: %v", err)
			}
		}(i)
	}
	wg.Wait()

	if winners != 1 {
		t.Fatalf("winners = %d, want exactly 1 (versionConflicts=%d other=%d)", winners, versionConflicts, otherErr)
	}
	if otherErr != 0 {
		t.Fatalf("unexpected errors occurred: %d", otherErr)
	}
	got, err := svc.GetAppeal(appeal.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.AppealApproved || got.Version != 2 {
		t.Fatalf("appeal state = %s v%d", got.Status, got.Version)
	}
	if len(got.History) != 1 || got.FinalDecision == nil || !got.FinalDecision.Won {
		t.Fatalf("exactly one winning history record expected: %+v", got.History)
	}
	if got.FinalDecision.Reviewer == "" {
		t.Fatal("winner reviewer missing")
	}
	view, _ := svc.RulesView()
	if _, ok := view.Revocations["R-ABUSE-001"]; !ok {
		t.Fatal("winning approval must revoke the bound R-ABUSE-001 rule")
	}
	for _, r := range view.EffectiveRules {
		if r.ID == "R-ABUSE-001" {
			t.Fatal("revoked rule still effective")
		}
	}
	entries, _ := svc.Audit(500)
	conflicts := 0
	for _, e := range entries {
		if e.Action == "appeal.decide_conflict" {
			conflicts++
		}
	}
	if conflicts == 0 {
		t.Fatal("losing concurrent attempts should be recorded in audit history")
	}
}

func TestConcurrentDecideWithoutVersionUsesStatusCAS(t *testing.T) {
	svc, _ := newTestService(t)
	appeal := createSingleRuleAppeal(t, svc, "滚蛋吧你", "请理性沟通")

	const n = 16
	var wg sync.WaitGroup
	wins, conflicts := 0, 0
	var mu sync.Mutex
	wg.Add(n)
	for i := 0; i < n; i++ {
		verdict := domain.VerdictApproved
		if i%2 == 0 {
			verdict = domain.VerdictRejected
		}
		go func(i int, v string) {
			defer wg.Done()
			_, _, err := svc.Decide(appeal.ID, DecisionRequest{Reviewer: "r", Verdict: v})
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				wins++
			} else if errors.Is(err, domain.ErrConflict) {
				conflicts++
			}
		}(i, verdict)
	}
	wg.Wait()
	if wins != 1 || conflicts != n-1 {
		t.Fatalf("wins=%d conflicts=%d, want 1/%d", wins, conflicts, n-1)
	}
	got, _ := svc.GetAppeal(appeal.ID)
	if len(got.History) != 1 {
		t.Fatalf("history must contain exactly one final decision, got %d", len(got.History))
	}
	// A second sequential decision must also conflict.
	_, _, err := svc.Decide(appeal.ID, DecisionRequest{Reviewer: "late", Verdict: domain.VerdictApproved})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second decision after final must conflict, got %v", err)
	}
}

func TestOptimisticVersionMismatchLeavesPending(t *testing.T) {
	svc, _ := newTestService(t)
	appeal := createSingleRuleAppeal(t, svc, "你去死", "请不要这样说")
	_, _, err := svc.Decide(appeal.ID, DecisionRequest{
		Reviewer: "r", Verdict: domain.VerdictApproved, ExpectedVersion: 99,
	})
	if !errors.Is(err, domain.ErrVersionStale) {
		t.Fatalf("expected ErrVersionStale, got %v", err)
	}
	got, _ := svc.GetAppeal(appeal.ID)
	if got.Status != domain.AppealPending || got.Version != 1 || len(got.History) != 0 {
		t.Fatalf("stale decision must not mutate appeal: %s v%d hist=%d", got.Status, got.Version, len(got.History))
	}
}

func TestApprovalRevokesOnlySelectedCorrespondingRule(t *testing.T) {
	svc, _ := newTestService(t)
	out, err := svc.CreateOutput(CreateOutputRequest{
		ContentID: "multi", Author: "u",
		Text: "有人发在线赌场链接，还让我加微信领福利。",
	})
	if err != nil {
		t.Fatal(err)
	}
	ruleSet := map[string]bool{}
	for _, h := range out.Hits {
		ruleSet[h.RuleID] = true
	}
	if !ruleSet["R-GAMBLE-001"] || !ruleSet["R-ADS-001"] {
		t.Fatalf("seed text should hit gambling+ads rules: %v", ruleSet)
	}
	edits := []EditInput{}
	for _, h := range out.Hits {
		edits = append(edits, EditInput{FragmentID: h.ID, Original: h.Text, Revised: "合规表述"})
	}
	appeal, err := svc.CreateAppeal(CreateAppealRequest{OriginalOutputID: out.ID, Appellant: "u", Edits: edits})
	if err != nil {
		t.Fatal(err)
	}
	// Requesting an unrelated rule is rejected and changes nothing.
	_, _, err = svc.Decide(appeal.ID, DecisionRequest{Reviewer: "r", Verdict: domain.VerdictApproved, RuleIDs: []string{"R-VIOL-001"}})
	if !errors.Is(err, domain.ErrBadRequest) {
		t.Fatalf("unbound scope must be bad request, got %v", err)
	}
	got, _ := svc.GetAppeal(appeal.ID)
	if got.Status != domain.AppealPending {
		t.Fatal("failed scope validation must not decide the appeal")
	}
	// Approve revoking only the gambling rule.
	_, rec, err := svc.Decide(appeal.ID, DecisionRequest{
		Reviewer: "rev-wang", Verdict: domain.VerdictApproved, RuleIDs: []string{"R-GAMBLE-001"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.ScopeRuleIDs) != 1 || rec.ScopeRuleIDs[0] != "R-GAMBLE-001" {
		t.Fatalf("scope = %v", rec.ScopeRuleIDs)
	}
	view, _ := svc.RulesView()
	if _, ok := view.Revocations["R-GAMBLE-001"]; !ok {
		t.Fatal("gambling rule should be revoked")
	}
	if _, ok := view.Revocations["R-ADS-001"]; ok {
		t.Fatal("only the corresponding selected rule may be revoked")
	}
	effective := map[string]bool{}
	for _, r := range view.EffectiveRules {
		effective[r.ID] = true
	}
	if effective["R-GAMBLE-001"] {
		t.Fatal("gambling rule should be inactive")
	}
	if !effective["R-ADS-001"] {
		t.Fatal("ads rule must remain effective")
	}
}

func TestRejectCreatesNoRevocation(t *testing.T) {
	svc, _ := newTestService(t)
	appeal := createSingleRuleAppeal(t, svc, "你是贱人", "你好")
	_, _, err := svc.Decide(appeal.ID, DecisionRequest{Reviewer: "r", Verdict: domain.VerdictRejected, Note: "违规成立"})
	if err != nil {
		t.Fatal(err)
	}
	view, _ := svc.RulesView()
	if _, ok := view.Revocations["R-ABUSE-001"]; ok {
		t.Fatalf("rejection must not revoke the appeal rule, got %v", view.Revocations["R-ABUSE-001"])
	}
	got, _ := svc.GetAppeal(appeal.ID)
	if got.Status != domain.AppealRejected || got.FinalDecision.Verdict != domain.VerdictRejected {
		t.Fatalf("unexpected rejection state: %+v", got.FinalDecision)
	}
}

func TestRollbackNeverRewritesHistory(t *testing.T) {
	svc, _ := newTestService(t)
	appeals, _ := svc.ListAppeals()
	var approved *domain.Appeal
	for _, a := range appeals {
		if a.Status == domain.AppealApproved {
			approved = a
		}
	}
	if approved == nil {
		t.Fatal("seed approved appeal missing")
	}
	before := *approved
	outputBefore, _ := svc.GetOutput(approved.OriginalOutputID)

	view, err := svc.RollbackRules(RollbackRequest{Actor: "admin-li", ToVersion: "rv-2026.09.01", Reason: "test rollback"})
	if err != nil {
		t.Fatal(err)
	}
	if view.ActiveVersion != "rv-2026.09.01" {
		t.Fatalf("active = %s", view.ActiveVersion)
	}
	after, _ := svc.GetAppeal(approved.ID)
	if after.RuleVersion != before.RuleVersion || after.Status != before.Status || after.Version != before.Version {
		t.Fatalf("appeal binding/state rewritten by rollback: before=%s %s v%d after=%s %s v%d",
			before.RuleVersion, before.Status, before.Version, after.RuleVersion, after.Status, after.Version)
	}
	if len(after.History) != len(before.History) || after.FinalDecision.Reviewer != before.FinalDecision.Reviewer {
		t.Fatal("decision history changed by rollback")
	}
	if after.FinalDecision.ID != before.FinalDecision.ID {
		t.Fatal("final decision record identity changed")
	}
	outputAfter, _ := svc.GetOutput(approved.OriginalOutputID)
	if outputAfter.OutputHash != outputBefore.OutputHash || outputAfter.RuleVersion != before.RuleVersion {
		t.Fatal("original output mutated by rollback")
	}
	if len(view.Rollbacks) != 1 || view.Rollbacks[0].ToVersion != "rv-2026.09.01" || view.Rollbacks[0].Actor != "admin-li" {
		t.Fatalf("rollback record missing: %+v", view.Rollbacks)
	}
	// Revocation survives the version-pointer change.
	if _, ok := view.Revocations["R-MISINFO-001"]; !ok {
		t.Fatal("appeal revocation must survive rollback")
	}
	// Roll forward again; revocation still filters the v2 rule.
	view2, err := svc.RollbackRules(RollbackRequest{Actor: "admin-li", ToVersion: "rv-2026.11.15"})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range view2.EffectiveRules {
		if r.ID == "R-MISINFO-001" {
			t.Fatal("revoked rule must stay inactive after roll-forward")
		}
	}
}

func TestStateAndAuditSurviveRestart(t *testing.T) {
	svc, dir := newTestService(t)
	appeal := createSingleRuleAppeal(t, svc, "废物东西", "理性发言")
	if _, _, err := svc.Decide(appeal.ID, DecisionRequest{Reviewer: "restart-reviewer", Verdict: domain.VerdictApproved}); err != nil {
		t.Fatal(err)
	}

	st2, err := store.New(dir, rulesSeed(t))
	if err != nil {
		t.Fatal(err)
	}
	svc2 := New(st2, moderation.New())
	if err := svc2.SeedIfEmpty(false); err != nil {
		t.Fatal(err)
	}
	got, err := svc2.GetAppeal(appeal.ID)
	if err != nil {
		t.Fatalf("appeal not persisted across restart: %v", err)
	}
	if got.Status != domain.AppealApproved || got.FinalDecision.Reviewer != "restart-reviewer" {
		t.Fatalf("decision lost across restart: %+v", got.FinalDecision)
	}
	entries, err := svc2.Audit(500)
	if err != nil || len(entries) == 0 {
		t.Fatalf("audit log not persisted: entries=%d err=%v", len(entries), err)
	}
	found := false
	for _, e := range entries {
		if e.Action == "appeal.decided" && e.Actor == "restart-reviewer" {
			found = true
		}
	}
	if !found {
		t.Fatal("decide audit entry missing after restart")
	}
}

func TestResetRestoresSeed(t *testing.T) {
	svc, _ := newTestService(t)
	createSingleRuleAppeal(t, svc, "你这个废物", "理性发言")
	if err := svc.Reset(); err != nil {
		t.Fatal(err)
	}
	outputs, _ := svc.ListOutputs()
	if len(outputs) != 4 {
		t.Fatalf("after reset outputs = %d, want seeded 4", len(outputs))
	}
	appeals, _ := svc.ListAppeals()
	pending := 0
	approved := 0
	for _, a := range appeals {
		switch a.Status {
		case domain.AppealPending:
			pending++
		case domain.AppealApproved:
			approved++
		}
	}
	if pending != 1 || approved != 1 {
		t.Fatalf("after reset seed appeals pending=%d approved=%d", pending, approved)
	}
}
