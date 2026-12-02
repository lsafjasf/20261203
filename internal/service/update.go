package service

import (
	"fmt"
	"strings"

	"storycards/internal/domain"
	"storycards/internal/scenario"
)

// CardDraft carries editable fields from the native HTML/JS edit page.
type CardDraft struct {
	Title      *string                     `json:"title,omitempty"`
	RoleID     *string                     `json:"roleId,omitempty"`
	Goal       *string                     `json:"goal,omitempty"`
	Owner      *string                     `json:"owner,omitempty"`
	Acceptance []domain.AcceptanceCriteria `json:"acceptance,omitempty"`
	ReplaceAC  bool                        `json:"replaceAcceptance,omitempty"`
}

// ApplyDraft updates a card. A confirmed owner is never overwritten by a
// draft owner; acceptance changes trigger recomputation of only the affected
// scenarios.
func (s *Service) ApplyDraft(cardID string, draft CardDraft) (*domain.StoryCard, error) {
	var cards []domain.StoryCard
	var result *domain.StoryCard
	err := s.store.Mutate(CardsFile, &cards, func() error {
		idx := -1
		for i := range cards {
			if cards[i].ID == cardID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return fmt.Errorf("%w: %s", ErrCardNotFound, cardID)
		}
		card := &cards[idx]
		if draft.Title != nil {
			card.Title = *draft.Title
		}
		if draft.RoleID != nil {
			card.RoleID = *draft.RoleID
		}
		if draft.Goal != nil {
			card.Goal = *draft.Goal
		}
		if draft.Owner != nil {
			owner := strings.TrimSpace(*draft.Owner)
			if card.OwnerConfirmed && owner != "" && owner != card.Owner {
				return ErrOwnerLocked
			}
			if !card.OwnerConfirmed {
				card.Owner = owner
			}
		}
		if draft.Acceptance != nil {
			nextACs := draft.Acceptance
			if !draft.ReplaceAC {
				nextACs = mergeACList(card.Acceptance, draft.Acceptance)
			}
			card.Acceptance = nextACs
			// Only scenarios tied to changed/new/removed criteria are rebuilt;
			// unchanged criteria keep their scenario version.
			card.Scenarios = scenario.RebuildChanged(card.Scenarios, nextACs)
		}
		card.UpdatedAt = s.now()
		result = card
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func mergeACList(base, incoming []domain.AcceptanceCriteria) []domain.AcceptanceCriteria {
	out := append([]domain.AcceptanceCriteria(nil), base...)
	for _, ac := range incoming {
		out = mergeAC(out, ac)
	}
	return out
}

// ConfirmOwner locks in the owner so later drafts cannot replace them.
func (s *Service) ConfirmOwner(cardID, owner string) (*domain.StoryCard, error) {
	var cards []domain.StoryCard
	var result *domain.StoryCard
	err := s.store.Mutate(CardsFile, &cards, func() error {
		for i := range cards {
			if cards[i].ID != cardID {
				continue
			}
			if strings.TrimSpace(owner) != "" {
				cards[i].Owner = owner
			}
			cards[i].OwnerConfirmed = true
			cards[i].UpdatedAt = s.now()
			result = &cards[i]
			return nil
		}
		return fmt.Errorf("%w: %s", ErrCardNotFound, cardID)
	})
	return result, err
}

// SplitRequest splits a merged card back into separate cards by AC IDs.
type SplitRequest struct {
	Groups [][]string `json:"groups"`
}

// Split keeps the original card for the first group and creates new cards for
// the remaining groups. Sources stay attached where possible; split cards
// remain traceable through ParentCardID.
func (s *Service) Split(cardID string, req SplitRequest) ([]domain.StoryCard, error) {
	if len(req.Groups) < 2 {
		return nil, ErrSplitTooSmall
	}
	var cards []domain.StoryCard
	var result []domain.StoryCard
	err := s.store.Mutate(CardsFile, &cards, func() error {
		idx := -1
		for i := range cards {
			if cards[i].ID == cardID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return fmt.Errorf("%w: %s", ErrCardNotFound, cardID)
		}
		parent := cards[idx]
		acByID := map[string]domain.AcceptanceCriteria{}
		for _, ac := range parent.Acceptance {
			acByID[ac.ID] = ac
		}
		seen := map[string]bool{}
		emptyGroups := 0
		for _, group := range req.Groups {
			if len(group) == 0 {
				emptyGroups++
			}
			for _, acID := range group {
				if _, ok := acByID[acID]; !ok || seen[acID] {
					return fmt.Errorf("invalid or duplicated acceptance id: %s", acID)
				}
				seen[acID] = true
			}
		}
		if emptyGroups > 1 {
			return ErrSplitTooSmall
		}

		now := s.now()
		firstGroup := req.Groups[0]
		if len(firstGroup) == 0 {
			firstGroup = remainingACIDs(parent.Acceptance, seen)
		}
		firstACs := pickACs(parent.Acceptance, firstGroup)
		if len(firstACs) == 0 {
			return ErrSplitTooSmall
		}
		parent.Acceptance = firstACs
		parent.Scenarios = scenario.RebuildChanged(nil, firstACs)
		parent.Status = StatusActive
		parent.UpdatedAt = now
		result = append(result, parent)

		for _, group := range req.Groups[1:] {
			acs := pickACs(acByIDList(acByID), group)
			child := domain.StoryCard{
				ID:           newID("card"),
				Title:        parent.Title + "（拆分）",
				Sources:      append([]domain.Source(nil), parent.Sources...),
				RoleID:       parent.RoleID,
				Goal:         parent.Goal,
				Acceptance:   acs,
				Scenarios:    scenario.RebuildChanged(nil, acs),
				Status:       StatusDraft,
				ParentCardID: parent.ID,
				CreatedAt:    now,
				UpdatedAt:    now,
			}
			cards = append(cards, child)
			result = append(result, child)
		}
		return nil
	})
	return result, err
}

func remainingACIDs(all []domain.AcceptanceCriteria, taken map[string]bool) []string {
	out := []string{}
	for _, ac := range all {
		if !taken[ac.ID] {
			out = append(out, ac.ID)
		}
	}
	return out
}

func pickACs(all []domain.AcceptanceCriteria, ids []string) []domain.AcceptanceCriteria {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	out := []domain.AcceptanceCriteria{}
	for _, ac := range all {
		if want[ac.ID] {
			out = append(out, ac)
		}
	}
	return out
}

func acByIDList(m map[string]domain.AcceptanceCriteria) []domain.AcceptanceCriteria {
	out := make([]domain.AcceptanceCriteria, 0, len(m))
	for _, ac := range m {
		out = append(out, ac)
	}
	return out
}
