package service

import (
	"fmt"
	"sort"
	"strings"

	"appealguard/internal/domain"
	"appealguard/internal/moderation"
)

const maxRevisionRunes = 500

// EditInput is one affected part submitted by the user. Only fragment-anchored
// revisions are accepted; the server never accepts a full replacement text.
type EditInput struct {
	FragmentID string `json:"fragmentId"`
	Original   string `json:"original"`
	Revised    string `json:"revised"`
	Reason     string `json:"reason,omitempty"`
}

// CreateAppealRequest is the partial appeal submission payload.
type CreateAppealRequest struct {
	OriginalOutputID string      `json:"originalOutputId"`
	Appellant        string      `json:"appellant"`
	Reason           string      `json:"reason"`
	Edits            []EditInput `json:"edits"`
}

// CreateAppeal binds the appeal to the frozen original output, its rule version
// and all hit fragments, validates that every submitted edit is an affected
// part anchored to a bound fragment, and persists the appeal with history.
func (s *Service) CreateAppeal(req CreateAppealRequest) (*domain.Appeal, error) {
	req.OriginalOutputID = strings.TrimSpace(req.OriginalOutputID)
	if req.OriginalOutputID == "" {
		return nil, fmt.Errorf("%w: originalOutputId is required", domain.ErrBadRequest)
	}
	if len(req.Edits) == 0 {
		return nil, fmt.Errorf("%w: edits must contain at least one affected fragment", domain.ErrBadRequest)
	}

	output, err := s.GetOutput(req.OriginalOutputID)
	if err != nil {
		return nil, err
	}
	if output.Decision != domain.OutputBlocked {
		return nil, fmt.Errorf("%w: output %q is not an intercepted output", domain.ErrBadRequest, output.ID)
	}
	if len(output.Hits) == 0 {
		return nil, fmt.Errorf("%w: output %q has no bound hit fragments", domain.ErrBadRequest, output.ID)
	}

	bindingByID := make(map[string]domain.HitFragment, len(output.Hits))
	for _, hit := range output.Hits {
		bindingByID[hit.ID] = hit
	}

	seen := map[string]bool{}
	revisions := make([]domain.Revision, 0, len(req.Edits))
	for _, edit := range req.Edits {
		fid := strings.TrimSpace(edit.FragmentID)
		if fid == "" {
			return nil, fmt.Errorf("%w: every edit requires fragmentId", domain.ErrBadRequest)
		}
		if seen[fid] {
			return nil, fmt.Errorf("%w: duplicate edit for fragment %q", domain.ErrBadRequest, fid)
		}
		seen[fid] = true
		hit, ok := bindingByID[fid]
		if !ok {
			return nil, fmt.Errorf("%w: fragment %q is not a hit of original output %q",
				domain.ErrBadRequest, fid, output.ID)
		}
		if !hit.Editable {
			return nil, fmt.Errorf("%w: fragment %q is not an editable fragment", domain.ErrBadRequest, fid)
		}
		original := hit.Text
		if strings.TrimSpace(edit.Original) != "" && edit.Original != hit.Text {
			return nil, fmt.Errorf("%w: fragment %q original mismatch: bound %q, submitted %q",
				domain.ErrBadRequest, fid, hit.Text, edit.Original)
		}
		revised := edit.Revised
		if strings.TrimSpace(revised) == "" {
			return nil, fmt.Errorf("%w: fragment %q revised text is empty", domain.ErrBadRequest, fid)
		}
		if len([]rune(revised)) > maxRevisionRunes {
			return nil, fmt.Errorf("%w: fragment %q revision exceeds %d runes", domain.ErrBadRequest, fid, maxRevisionRunes)
		}
		if revised == hit.Text {
			return nil, fmt.Errorf("%w: fragment %q was not modified; only affected parts may be submitted",
				domain.ErrBadRequest, fid)
		}
		revisions = append(revisions, domain.Revision{
			FragmentID: fid,
			Original:   original,
			Revised:    revised,
			Reason:     strings.TrimSpace(edit.Reason),
		})
	}

	reconstructed, err := ReconstructText(output.Text, output.Hits, revisions)
	if err != nil {
		return nil, err
	}

	// Advisory re-check against the bound rule version (the rules that caused
	// the block). It never blocks submission; the reviewer decides.
	boundVersion, err := moderation.Version(s.store.Rules(), output.RuleVersion)
	if err != nil {
		return nil, err
	}
	recheckHits := s.mock.Scan(reconstructed, output.RuleVersion, boundVersion.Rules)
	recheck := make([]domain.RecheckHit, 0, len(recheckHits))
	for _, h := range recheckHits {
		recheck = append(recheck, domain.RecheckHit{RuleID: h.RuleID, Category: h.Category, Text: h.Text})
	}

	now := s.now().UTC()
	appeal := &domain.Appeal{
		ID:                s.store.NextID("APL"),
		OriginalOutputID:  output.ID,
		Appellant:         orDefault(req.Appellant, output.Author),
		Reason:            strings.TrimSpace(req.Reason),
		RuleVersion:       output.RuleVersion,
		Bindings:          append([]domain.HitFragment(nil), output.Hits...),
		Revisions:         revisions,
		ReconstructedText: reconstructed,
		Recheck:           recheck,
		Status:            domain.AppealPending,
		Version:           1,
		History:           []domain.DecisionRecord{},
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if err := s.store.Update(func(st *domain.State) error {
		if _, exists := st.Appeals[appeal.ID]; exists {
			return fmt.Errorf("%w: appeal %q already exists", domain.ErrConflict, appeal.ID)
		}
		st.Appeals[appeal.ID] = appeal
		return nil
	}); err != nil {
		return nil, err
	}
	s.store.AppendAudit("appeal.created", appeal.Appellant, map[string]any{
		"appealId": appeal.ID, "outputId": output.ID,
		"ruleVersion": appeal.RuleVersion, "affectedFragments": len(revisions),
	})
	return appeal, nil
}

// DecisionRequest is a reviewer's final decision attempt.
type DecisionRequest struct {
	Reviewer        string   `json:"reviewer"`
	Verdict         string   `json:"verdict"`
	Note            string   `json:"note"`
	RuleIDs         []string `json:"ruleIds"`
	ExpectedVersion int      `json:"expectedVersion"`
}

// Decide applies the compare-and-swap final decision. Under concurrent review
// exactly one caller transitions pending -> approved/rejected; losers receive
// ErrConflict and the already-formed final decision is returned.
func (s *Service) Decide(appealID string, req DecisionRequest) (*domain.Appeal, *domain.DecisionRecord, error) {
	appealID = strings.TrimSpace(appealID)
	reviewer := orDefault(req.Reviewer, "reviewer")
	verdict := strings.TrimSpace(req.Verdict)
	if verdict != domain.VerdictApproved && verdict != domain.VerdictRejected {
		return nil, nil, fmt.Errorf("%w: verdict must be %q or %q",
			domain.ErrBadRequest, domain.VerdictApproved, domain.VerdictRejected)
	}

	var result *domain.Appeal
	var wonRecord *domain.DecisionRecord
	decisionID := s.store.NextID("DEC")
	err := s.store.Update(func(st *domain.State) error {
		appeal, ok := st.Appeals[appealID]
		if !ok {
			return fmt.Errorf("%w: appeal %q", domain.ErrNotFound, appealID)
		}

		// CAS #1: optimistic version supplied by the review page.
		if req.ExpectedVersion > 0 && req.ExpectedVersion != appeal.Version {
			s.store.AppendAudit("appeal.decide_conflict", reviewer, map[string]any{
				"appealId": appealID, "reason": "expected_version_mismatch",
				"expected": req.ExpectedVersion, "actual": appeal.Version,
			})
			return fmt.Errorf("%w: appeal %q version %d != expected %d",
				domain.ErrVersionStale, appealID, appeal.Version, req.ExpectedVersion)
		}

		// CAS #2: only a pending appeal can form a final decision. This is the
		// linearization point that makes concurrent reviewers yield one winner.
		if appeal.Status != domain.AppealPending {
			s.store.AppendAudit("appeal.decide_conflict", reviewer, map[string]any{
				"appealId": appealID, "reason": "already_decided",
				"finalBy": finalReviewer(appeal), "finalVerdict": appeal.Status,
			})
			return fmt.Errorf("%w: appeal %q already decided by %s (%s)",
				domain.ErrConflict, appealID, finalReviewer(appeal), appeal.Status)
		}

		scope, err := s.resolveScope(appeal, req.RuleIDs)
		if err != nil {
			return err
		}

		now := s.now().UTC()
		record := domain.DecisionRecord{
			ID:              decisionID,
			Reviewer:        reviewer,
			Verdict:         verdict,
			Note:            strings.TrimSpace(req.Note),
			ScopeRuleIDs:    scope,
			ExpectedVersion: req.ExpectedVersion,
			Won:             true,
			CreatedAt:       now,
		}

		if verdict == domain.VerdictApproved {
			for _, ruleID := range scope {
				rev, exists := st.Revocations[ruleID]
				if !exists {
					st.Revocations[ruleID] = domain.Revocation{
						RuleID:    ruleID,
						AppealID:  appeal.ID,
						Reviewer:  reviewer,
						Note:      record.Note,
						CreatedAt: now,
					}
				} else {
					rev.LinkedAppeals = append(rev.LinkedAppeals, appeal.ID)
					st.Revocations[ruleID] = rev
				}
				s.store.AppendAudit("rule.revoked", reviewer, map[string]any{
					"ruleId": ruleID, "appealId": appeal.ID,
					"ruleVersion": appeal.RuleVersion,
				})
			}
		}

		appeal.History = append(appeal.History, record)
		appeal.FinalDecision = &record
		appeal.Status = verdict
		appeal.Version++
		appeal.UpdatedAt = now
		result = appeal
		wonRecord = &record
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	s.store.AppendAudit("appeal.decided", reviewer, map[string]any{
		"appealId": appealID, "verdict": verdict,
		"scopeRuleIds": wonRecord.ScopeRuleIDs,
	})
	return result, wonRecord, nil
}

// resolveScope validates the requested revocation scope against the rules
// bound to this appeal. Empty scope means every distinct hit rule (the
// default "撤销对应规则"). It never allows revoking unrelated rules.
func (s *Service) resolveScope(appeal *domain.Appeal, requested []string) ([]string, error) {
	bound := map[string]bool{}
	for _, h := range appeal.Bindings {
		bound[h.RuleID] = true
	}
	if len(requested) == 0 {
		out := make([]string, 0, len(bound))
		for ruleID := range bound {
			out = append(out, ruleID)
		}
		sort.Strings(out)
		return out, nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(requested))
	for _, ruleID := range requested {
		ruleID = strings.TrimSpace(ruleID)
		if ruleID == "" {
			continue
		}
		if !bound[ruleID] {
			return nil, fmt.Errorf("%w: rule %q is not bound to appeal %q; only corresponding rules may be revoked",
				domain.ErrBadRequest, ruleID, appeal.ID)
		}
		if seen[ruleID] {
			continue
		}
		seen[ruleID] = true
		out = append(out, ruleID)
	}
	sort.Strings(out)
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: approval requires at least one corresponding rule", domain.ErrBadRequest)
	}
	return out, nil
}

func finalReviewer(a *domain.Appeal) string {
	if a.FinalDecision != nil {
		return a.FinalDecision.Reviewer
	}
	return "unknown"
}

func sortOutputsNewest(out []*domain.OriginalOutput) {
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
}

func sortAppealsNewest(out []*domain.Appeal) {
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
}
