package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var allowedSources = map[string]string{
	"web_feedback":    "样本审核页",
	"mobile_app":      "移动客户端",
	"api_gateway":     "API 网关",
	"support_ticket":  "客服工单",
	"internal_review": "内部审核",
}

var identifierPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:_\-.]{0,127}$`)

type ValidationError struct {
	Issues []string `json:"issues"`
}

func (e *ValidationError) Error() string {
	return "invalid feedback: " + strings.Join(e.Issues, "; ")
}

var ErrNotFound = errors.New("sample not found")

func NormalizeSource(source string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(source))
	if normalized == "" {
		return "", &ValidationError{Issues: []string{"source is required"}}
	}
	if _, ok := allowedSources[normalized]; !ok {
		return "", &ValidationError{Issues: []string{fmt.Sprintf("unsupported source %q; allowed: %s", source, strings.Join(AllowedSourceNames(), ", "))}}
	}
	return normalized, nil
}

func AllowedSourceNames() []string {
	names := make([]string, 0, len(allowedSources))
	for name := range allowedSources {
		names = append(names, name)
	}
	return names
}

func SourceLabel(source string) string {
	if label, ok := allowedSources[source]; ok {
		return label
	}
	return source
}

func ValidateFeedbackInput(in FeedbackInput) error {
	var issues []string
	if _, err := NormalizeSource(in.Source); err != nil {
		if validation, ok := err.(*ValidationError); ok {
			issues = append(issues, validation.Issues...)
		}
	}
	action := FeedbackAction(strings.ToLower(strings.TrimSpace(in.Action)))
	if !action.Valid() {
		issues = append(issues, "action must be one of accepted, modified, rejected")
	}
	if strings.TrimSpace(in.Prompt) == "" {
		issues = append(issues, "prompt is required")
	}
	if len([]rune(in.Prompt)) > 12000 {
		issues = append(issues, "prompt is too long (max 12000 characters)")
	}
	if len([]rune(in.Answer)) > 20000 || len([]rune(in.RevisedAnswer)) > 20000 || len([]rune(in.Comment)) > 8000 {
		issues = append(issues, "text fields exceed allowed length")
	}
	if action == ActionModified && strings.TrimSpace(in.RevisedAnswer) == "" {
		issues = append(issues, "modified feedback requires revised_answer")
	}
	if action != ActionModified && strings.TrimSpace(in.Answer) == "" {
		issues = append(issues, "answer is required for accepted or rejected feedback")
	}
	if in.EventID != "" && !identifierPattern.MatchString(in.EventID) {
		issues = append(issues, "event_id must use letters, digits, ':', '_', '-' or '.' and be at most 128 characters")
	}
	if len([]rune(in.SourceRef)) > 200 {
		issues = append(issues, "source_ref is too long")
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}
