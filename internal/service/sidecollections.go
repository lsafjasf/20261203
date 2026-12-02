package service

import (
	"fmt"
	"strings"

	"storycards/internal/domain"
)

// ListOpenQuestions returns pending items, optionally filtered by card.
func (s *Service) ListOpenQuestions(cardID string) ([]domain.OpenQuestion, error) {
	var questions []domain.OpenQuestion
	if err := s.store.Load(QuestionsFile, &questions); err != nil {
		return nil, err
	}
	return filterQuestions(questions, cardID), nil
}

func filterQuestions(all []domain.OpenQuestion, cardID string) []domain.OpenQuestion {
	if cardID == "" {
		return all
	}
	out := []domain.OpenQuestion{}
	for _, q := range all {
		if q.CardID == cardID {
			out = append(out, q)
		}
	}
	return out
}

// AddOpenQuestion appends a pending item to a card.
func (s *Service) AddOpenQuestion(cardID, text string) (*domain.OpenQuestion, error) {
	if _, err := s.GetCard(cardID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("question text is required")
	}
	question := domain.OpenQuestion{
		ID: newID("oq"), CardID: cardID, Text: text, CreatedAt: s.now(),
	}
	var questions []domain.OpenQuestion
	err := s.store.Mutate(QuestionsFile, &questions, func() error {
		questions = append(questions, question)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &question, nil
}

// ResolveOpenQuestion marks a pending item as resolved.
func (s *Service) ResolveOpenQuestion(id string) error {
	var questions []domain.OpenQuestion
	return s.store.Mutate(QuestionsFile, &questions, func() error {
		for i := range questions {
			if questions[i].ID == id {
				questions[i].Resolved = true
				return nil
			}
		}
		return fmt.Errorf("open question not found: %s", id)
	})
}

// ListConflicts returns conflict records, optionally filtered by card.
func (s *Service) ListConflicts(cardID string) ([]domain.Conflict, error) {
	var conflicts []domain.Conflict
	if err := s.store.Load(ConflictsFile, &conflicts); err != nil {
		return nil, err
	}
	if cardID == "" {
		return conflicts, nil
	}
	out := []domain.Conflict{}
	for _, c := range conflicts {
		if c.CardID == cardID {
			out = append(out, c)
		}
	}
	return out, nil
}

// ResolveConflict marks a conflict as resolved.
func (s *Service) ResolveConflict(id string) error {
	var conflicts []domain.Conflict
	return s.store.Mutate(ConflictsFile, &conflicts, func() error {
		for i := range conflicts {
			if conflicts[i].ID == id {
				conflicts[i].Resolved = true
				return nil
			}
		}
		return fmt.Errorf("%w: %s", ErrConflictMissing, id)
	})
}
