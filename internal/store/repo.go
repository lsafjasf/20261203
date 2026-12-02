package store

import (
	"fmt"

	"contractdispatch/internal/domain"
)

const (
	fileContracts   = "contracts"
	fileReviewers   = "reviewers"
	fileAssignments = "assignments"
	fileReassigns   = "reassignments"
	fileOpinions    = "opinions"
	fileSnapshots   = "load_snapshots"
	fileRisks       = "risk_basis"
)

func (s *Store) LoadContracts() ([]domain.Contract, error) {
	return readJSON[domain.Contract](s, fileContracts)
}

func (s *Store) SaveContracts(items []domain.Contract) error {
	return writeJSON(s, fileContracts, items)
}

func (s *Store) UpsertContract(c domain.Contract) error {
	items, err := s.LoadContracts()
	if err != nil {
		return err
	}
	replaced := false
	for i := range items {
		if items[i].ID == c.ID {
			items[i] = c
			replaced = true
			break
		}
	}
	if !replaced {
		items = append(items, c)
	}
	return s.SaveContracts(items)
}

func (s *Store) GetContract(id string) (domain.Contract, error) {
	items, err := s.LoadContracts()
	if err != nil {
		return domain.Contract{}, err
	}
	for _, c := range items {
		if c.ID == id {
			return c, nil
		}
	}
	return domain.Contract{}, fmt.Errorf("%w: contract %s", ErrNotFound, id)
}

func (s *Store) LoadReviewers() ([]domain.Reviewer, error) {
	return readJSON[domain.Reviewer](s, fileReviewers)
}

func (s *Store) SaveReviewers(items []domain.Reviewer) error {
	return writeJSON(s, fileReviewers, items)
}

func (s *Store) GetReviewer(id string) (domain.Reviewer, error) {
	items, err := s.LoadReviewers()
	if err != nil {
		return domain.Reviewer{}, err
	}
	for _, r := range items {
		if r.ID == id {
			return r, nil
		}
	}
	return domain.Reviewer{}, fmt.Errorf("%w: reviewer %s", ErrNotFound, id)
}

func (s *Store) LoadAssignments() ([]domain.Assignment, error) {
	return readJSON[domain.Assignment](s, fileAssignments)
}

func (s *Store) SaveAssignments(items []domain.Assignment) error {
	return writeJSON(s, fileAssignments, items)
}

func (s *Store) LoadReassignments() ([]domain.ReassignmentRecord, error) {
	return readJSON[domain.ReassignmentRecord](s, fileReassigns)
}

func (s *Store) AppendReassignment(r domain.ReassignmentRecord) error {
	items, err := s.LoadReassignments()
	if err != nil {
		return err
	}
	items = append(items, r)
	return writeJSON(s, fileReassigns, items)
}

func (s *Store) LoadOpinions() ([]domain.ReviewOpinion, error) {
	return readJSON[domain.ReviewOpinion](s, fileOpinions)
}

func (s *Store) AppendOpinion(o domain.ReviewOpinion) error {
	items, err := s.LoadOpinions()
	if err != nil {
		return err
	}
	items = append(items, o)
	return writeJSON(s, fileOpinions, items)
}

func (s *Store) LoadSnapshots() ([]domain.LoadSnapshot, error) {
	return readJSON[domain.LoadSnapshot](s, fileSnapshots)
}

func (s *Store) AppendSnapshot(snap domain.LoadSnapshot) error {
	items, err := s.LoadSnapshots()
	if err != nil {
		return err
	}
	items = append(items, snap)
	return writeJSON(s, fileSnapshots, items)
}

func (s *Store) LoadRisks() ([]domain.RiskBasis, error) {
	return readJSON[domain.RiskBasis](s, fileRisks)
}

func (s *Store) SaveRisks(items []domain.RiskBasis) error {
	return writeJSON(s, fileRisks, items)
}
