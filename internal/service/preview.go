package service

import (
	"strings"

	"defectreview/internal/matching"
	"defectreview/internal/model"
)

type PreviewInput struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Fields      map[string]string `json:"fields"`
}

type PreviewResult struct {
	MatchKey    string                      `json:"matchKey"`
	MatchBasis  string                      `json:"matchBasis"`
	Fields      map[string]string           `json:"fields"`
	Suggestions map[string]model.Suggestion `json:"suggestions"`
	Candidates  []matching.Candidate        `json:"candidates"`
}

func (s *Service) Preview(input PreviewInput) PreviewResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fields, _ := NormalizeFields(input.Fields)
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = fields[model.FieldTitle]
	}
	description := strings.TrimSpace(input.Description)
	if description == "" {
		description = fields[model.FieldDescription]
	}
	report := &model.Report{
		Fields:  make(map[string]*model.FieldState),
		Sources: []model.Source{{Subject: title, Body: description}},
	}
	ensureFields(report)
	for name, value := range fields {
		report.Fields[name].Value = strings.TrimSpace(value)
	}
	if report.Fields[model.FieldTitle].Value == "" {
		report.Fields[model.FieldTitle].Value = title
	}
	if report.Fields[model.FieldDescription].Value == "" {
		report.Fields[model.FieldDescription].Value = description
	}
	suggestions := s.enricher.Suggest(report, s.now())
	key, basis := matching.Key(title, description)
	return PreviewResult{
		MatchKey:    key,
		MatchBasis:  basis,
		Fields:      fields,
		Suggestions: suggestions,
		Candidates:  matching.Candidates(s.data.Reports, title, description, 5),
	}
}

func (s *Service) Match(title, description string) (string, []matching.Candidate) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	key, _ := matching.Key(title, description)
	return key, matching.Candidates(s.data.Reports, title, description, 10)
}
