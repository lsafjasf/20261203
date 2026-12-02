package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"codesum/internal/model"
)

func (s *Store) loadReviews() (*model.ReviewFile, error) {
	data, err := os.ReadFile(filepath.Join(s.root, reviewFile))
	if errors.Is(err, os.ErrNotExist) {
		return &model.ReviewFile{Reviews: map[string]*model.Review{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var doc model.ReviewFile
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Reviews == nil {
		doc.Reviews = map[string]*model.Review{}
	}
	return &doc, nil
}

// ListReviews returns all human review records.
func (s *Store) ListReviews() (*model.ReviewFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadReviews()
}

// GetReview returns one review record and whether it exists.
func (s *Store) GetReview(fileID string) (*model.Review, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.loadReviews()
	if err != nil {
		return nil, false, err
	}
	review, ok := doc.Reviews[fileID]
	return review, ok, nil
}

// UpsertReview replaces confirmation/paragraphs or appends one comment.
func (s *Store) UpsertReview(fileID string, mutate func(*model.Review)) (*model.Review, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.loadReviews()
	if err != nil {
		return nil, err
	}
	review := doc.Reviews[fileID]
	if review == nil {
		review = &model.Review{FileID: fileID}
		doc.Reviews[fileID] = review
	}
	mutate(review)
	review.UpdatedAt = time.Now().UTC()
	doc.UpdatedAt = review.UpdatedAt
	if err := writeJSON(filepath.Join(s.root, reviewFile), doc); err != nil {
		return nil, err
	}
	return review, nil
}
