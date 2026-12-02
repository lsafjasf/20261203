package service

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"storycards/internal/domain"
	"storycards/internal/mockcandidates"
	"storycards/internal/scenario"
)

// ConvertRequest selects issues to merge into one story card.
type ConvertRequest struct {
	IssueIDs []string `json:"issueIds"`
	RoleID   string   `json:"roleId"`
	Goal     string   `json:"goal"`
	Owner    string   `json:"owner"`
}

// ConvertToCard merges one or more similar issues into a new story card.
// Source, acceptance criteria and owner are preserved; conflicts between
// merged issues are recorded and open questions are raised.
func (s *Service) ConvertToCard(req ConvertRequest) (*domain.StoryCard, error) {
	if len(req.IssueIDs) == 0 {
		return nil, ErrEmptySelection
	}
	var issues []domain.Issue
	if err := s.store.Load(IssuesFile, &issues); err != nil {
		return nil, err
	}
	selected := make([]domain.Issue, 0, len(req.IssueIDs))
	for _, id := range req.IssueIDs {
		idx := findIssue(issues, id)
		if idx < 0 {
			return nil, fmt.Errorf("%w: %s", ErrIssueNotFound, id)
		}
		selected = append(selected, issues[idx])
	}

	card := domain.StoryCard{
		ID:             newID("card"),
		Title:          selected[0].Title,
		Status:         StatusDraft,
		Owner:          req.Owner,
		OwnerConfirmed: false,
		RoleID:         req.RoleID,
		Goal:           req.Goal,
		CreatedAt:      s.now(),
		UpdatedAt:      s.now(),
	}
	for _, issue := range selected {
		cur := issue.Current
		card.Sources = append(card.Sources, cur.Source)
		for _, ac := range cur.Acceptance {
			card.Acceptance = mergeAC(card.Acceptance, ac)
		}
	}
	for _, ac := range card.Acceptance {
		card.Scenarios = append(card.Scenarios, scenario.FromAcceptance(ac, 1))
	}

	conflicts := detectConflicts(card.ID, selected)
	questions := buildOpenQuestions(card.ID, selected, len(conflicts) > 0)
	for _, c := range conflicts {
		card.ConflictIDs = append(card.ConflictIDs, c.ID)
	}

	var cards []domain.StoryCard
	var existingConflicts []domain.Conflict
	var existingQuestions []domain.OpenQuestion
	err := func() error {
		s.store.Lock()
		defer s.store.Unlock()
		if err := s.store.ReadLocked(CardsFile, &cards); err != nil {
			return err
		}
		cards = append(cards, card)
		if err := s.store.WriteLocked(CardsFile, cards); err != nil {
			return err
		}
		return s.persistSideCollectionsLocked(conflicts, questions, &existingConflicts, &existingQuestions)
	}()
	if err != nil {
		return nil, err
	}
	// Rebuild the card inside the slice so returned pointers share persisted IDs.
	for i := range cards {
		if cards[i].ID == card.ID {
			return &cards[i], nil
		}
	}
	return &card, nil
}

func (s *Service) persistSideCollectionsLocked(conflicts []domain.Conflict, questions []domain.OpenQuestion,
	existingConflicts *[]domain.Conflict, existingQuestions *[]domain.OpenQuestion) error {
	if err := s.store.ReadLocked(ConflictsFile, existingConflicts); err != nil {
		return err
	}
	*existingConflicts = append(*existingConflicts, conflicts...)
	if err := s.store.WriteLocked(ConflictsFile, *existingConflicts); err != nil {
		return err
	}
	if err := s.store.ReadLocked(QuestionsFile, existingQuestions); err != nil {
		return err
	}
	*existingQuestions = append(*existingQuestions, questions...)
	return s.store.WriteLocked(QuestionsFile, *existingQuestions)
}

func mergeAC(into []domain.AcceptanceCriteria, ac domain.AcceptanceCriteria) []domain.AcceptanceCriteria {
	for _, existing := range into {
		if existing.ID == ac.ID || strings.TrimSpace(existing.Text) == strings.TrimSpace(ac.Text) {
			return into
		}
	}
	return append(into, ac)
}

func detectConflicts(cardID string, issues []domain.Issue) []domain.Conflict {
	if len(issues) < 2 {
		return nil
	}
	conflicts := []domain.Conflict{}
	reporters := map[string]bool{}
	titles := map[string]bool{}
	ids := make([]string, 0, len(issues))
	for _, issue := range issues {
		reporters[issue.Reporter] = true
		titles[strings.TrimSpace(issue.Title)] = true
		ids = append(ids, issue.ID)
	}
	if len(titles) > 1 {
		conflicts = append(conflicts, domain.Conflict{
			ID: newID("cfl"), CardID: cardID, IssueIDs: append([]string(nil), ids...),
			Field: "title", Detail: "合并的问题单标题不一致，需要确认故事卡最终标题",
			Resolved: false, CreatedAt: time.Now(),
		})
	}
	if len(reporters) > 1 {
		conflicts = append(conflicts, domain.Conflict{
			ID: newID("cfl"), CardID: cardID, IssueIDs: append([]string(nil), ids...),
			Field: "reporter", Detail: "多个报告人提交了相似问题，需确认统一对接人",
			Resolved: false, CreatedAt: time.Now(),
		})
	}
	return conflicts
}

func buildOpenQuestions(cardID string, issues []domain.Issue, hasConflict bool) []domain.OpenQuestion {
	out := []domain.OpenQuestion{}
	if hasConflict {
		out = append(out, domain.OpenQuestion{
			ID: newID("oq"), CardID: cardID,
			Text:      "存在冲突记录，请确认合并后的字段取值",
			CreatedAt: time.Now(),
		})
	}
	for _, issue := range issues {
		if strings.TrimSpace(issue.Reporter) == "" {
			out = append(out, domain.OpenQuestion{
				ID: newID("oq"), CardID: cardID,
				Text:      "问题单 " + issue.ID + " 缺少报告人信息",
				CreatedAt: time.Now(),
			})
		}
	}
	return out
}

// ListCards returns all story cards, newest first.
func (s *Service) ListCards() ([]domain.StoryCard, error) {
	var cards []domain.StoryCard
	if err := s.store.Load(CardsFile, &cards); err != nil {
		return nil, err
	}
	sort.Slice(cards, func(i, j int) bool { return cards[i].UpdatedAt.After(cards[j].UpdatedAt) })
	return cards, nil
}

func (s *Service) GetCard(id string) (*domain.StoryCard, error) {
	cards, err := s.ListCards()
	if err != nil {
		return nil, err
	}
	for i := range cards {
		if cards[i].ID == id {
			return &cards[i], nil
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrCardNotFound, id)
}

// CandidateResponse exposes locally generated role and goal suggestions.
type CandidateResponse struct {
	Roles []domain.Role          `json:"roles"`
	Goals []domain.GoalCandidate `json:"goals"`
}

// Candidates generates role and goal candidates from the local mock based on
// the merged text of the selected issues.
func (s *Service) Candidates(issueIDs []string) (CandidateResponse, error) {
	issues, err := s.ListIssues()
	if err != nil {
		return CandidateResponse{}, err
	}
	var text strings.Builder
	for _, id := range issueIDs {
		idx := findIssue(issues, id)
		if idx < 0 {
			return CandidateResponse{}, fmt.Errorf("%w: %s", ErrIssueNotFound, id)
		}
		text.WriteString(issues[idx].Title)
		text.WriteString(" ")
		text.WriteString(issues[idx].Description)
		text.WriteString(" ")
	}
	roles := mockcandidates.RoleCandidates(text.String(), 3)
	goals := mockcandidates.GoalCandidates(roles[0], text.String(), 3)
	return CandidateResponse{Roles: roles, Goals: goals}, nil
}

func newID(prefix string) string {
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(buf))
}
