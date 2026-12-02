// Package service holds the business rules for issue ingestion, story-card
// conversion, splitting and incremental scenario recomputation.
package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"storycards/internal/domain"
	"storycards/internal/store"
)

const (
	IssuesFile    = "issues.json"
	CardsFile     = "story_cards.json"
	QuestionsFile = "open_questions.json"
	ConflictsFile = "conflicts.json"
	RolesFile     = "roles.json"

	StatusDraft    = "draft"
	StatusActive   = "active"
	StatusSplit    = "split"
	StatusArchived = "archived"
)

var (
	ErrIssueNotFound   = errors.New("issue not found")
	ErrCardNotFound    = errors.New("story card not found")
	ErrOwnerLocked     = errors.New("owner already confirmed and cannot be overwritten by draft")
	ErrEmptySelection  = errors.New("at least one issue is required")
	ErrSplitTooSmall   = errors.New("each split must keep at least one acceptance criterion")
	ErrConflictMissing = errors.New("conflict not found")
)

type Service struct {
	store     *store.Store
	staticDir string
	now       func() time.Time
}

func New(st *store.Store, staticDir string) *Service {
	return &Service{store: st, staticDir: staticDir, now: time.Now}
}

func (s *Service) StaticDir() string { return s.staticDir }

// SetClock overrides the time source (used by tests).
func (s *Service) SetClock(fn func() time.Time) { s.now = fn }

// IngestIssue merges a new revision of a problem ticket into the issue
// identified by its stable ID. Identical content does not create a version.
func (s *Service) IngestIssue(in domain.IssueVersion, stableID, channel string) (*domain.Issue, bool, error) {
	if strings.TrimSpace(stableID) == "" {
		return nil, false, errors.New("stable id is required")
	}
	if in.ReceivedAt.IsZero() {
		in.ReceivedAt = s.now()
	}

	var issues []domain.Issue
	var result *domain.Issue
	created := false
	err := s.store.Mutate(IssuesFile, &issues, func() error {
		idx := findIssue(issues, stableID)
		if idx < 0 {
			if in.Version == 0 {
				in.Version = 1
			}
			in.Source = domain.Source{
				IssueID: stableID, Title: in.Title, Reporter: in.Reporter,
				Version: in.Version, Channel: channel,
			}
			issue := domain.Issue{
				ID:            stableID,
				Title:         in.Title,
				Description:   in.Description,
				Reporter:      in.Reporter,
				StableKey:     stableID,
				LatestVersion: in.Version,
				Current:       copyVersion(in),
				History:       []domain.IssueVersion{in},
				UpdatedAt:     s.now(),
			}
			issues = append(issues, issue)
			result = &issue
			created = true
			return nil
		}
		issue := &issues[idx]
		if sameAsCurrent(issue.Current, in) {
			result = issue
			return nil
		}
		next := issue.LatestVersion + 1
		if in.Version > next {
			next = in.Version
		}
		in.Version = next
		in.Source = domain.Source{
			IssueID: stableID, Title: in.Title, Reporter: in.Reporter,
			Version: in.Version, Channel: channel,
		}
		issue.History = append(issue.History, in)
		issue.LatestVersion = next
		issue.Current = copyVersion(in)
		issue.Title, issue.Description, issue.Reporter = in.Title, in.Description, in.Reporter
		issue.UpdatedAt = s.now()
		result = issue
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return result, created, nil
}

func findIssue(issues []domain.Issue, id string) int {
	for i := range issues {
		if issues[i].ID == id || issues[i].StableKey == id {
			return i
		}
	}
	return -1
}

func copyVersion(in domain.IssueVersion) *domain.IssueVersion {
	cp := in
	cp.Acceptance = append([]domain.AcceptanceCriteria(nil), in.Acceptance...)
	return &cp
}

func sameAsCurrent(cur *domain.IssueVersion, in domain.IssueVersion) bool {
	if cur == nil {
		return false
	}
	return cur.Title == in.Title && cur.Description == in.Description &&
		cur.Reporter == in.Reporter && acsEqual(cur.Acceptance, in.Acceptance)
}

func acsEqual(a, b []domain.AcceptanceCriteria) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ListIssues returns all merged issues, newest first.
func (s *Service) ListIssues() ([]domain.Issue, error) {
	var issues []domain.Issue
	if err := s.store.Load(IssuesFile, &issues); err != nil {
		return nil, err
	}
	sort.Slice(issues, func(i, j int) bool { return issues[i].UpdatedAt.After(issues[j].UpdatedAt) })
	return issues, nil
}

func (s *Service) GetIssue(id string) (*domain.Issue, error) {
	issues, err := s.ListIssues()
	if err != nil {
		return nil, err
	}
	if idx := findIssue(issues, id); idx >= 0 {
		return &issues[idx], nil
	}
	return nil, fmt.Errorf("%w: %s", ErrIssueNotFound, id)
}
