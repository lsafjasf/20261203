package service

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"defectreview/internal/matching"
	"defectreview/internal/model"
)

type IntakeInput struct {
	Kind       string            `json:"kind"`
	From       string            `json:"from"`
	Subject    string            `json:"subject"`
	Body       string            `json:"body"`
	MessageID  string            `json:"messageId"`
	Fields     map[string]string `json:"fields"`
	ReceivedAt *time.Time        `json:"receivedAt"`
}

type IntakeResult struct {
	EmailID       string           `json:"emailId"`
	ReportID      string           `json:"reportId"`
	Created       bool             `json:"created"`
	Duplicate     bool             `json:"duplicate"`
	MatchScore    float64          `json:"matchScore,omitempty"`
	Strategy      string           `json:"strategy,omitempty"`
	SourceID      string           `json:"sourceId"`
	Title         string           `json:"title"`
	MatchKey      string           `json:"matchKey"`
	MergedFields  []string         `json:"mergedFields"`
	SkippedFields []string         `json:"skippedFields"`
	Conflicts     []model.Conflict `json:"conflicts"`
	IgnoredFields []string         `json:"ignoredFields,omitempty"`
	Version       int              `json:"version"`
}

var fieldAliases = map[string]string{
	"title":        model.FieldTitle,
	"summary":      model.FieldTitle,
	"subject":      model.FieldTitle,
	"标题":           model.FieldTitle,
	"主题":           model.FieldTitle,
	"component":    model.FieldComponent,
	"module":       model.FieldComponent,
	"业务模块":         model.FieldComponent,
	"模块":           model.FieldComponent,
	"severity":     model.FieldSeverity,
	"level":        model.FieldSeverity,
	"严重程度":         model.FieldSeverity,
	"严重级别":         model.FieldSeverity,
	"frequency":    model.FieldFrequency,
	"freq":         model.FieldFrequency,
	"频率":           model.FieldFrequency,
	"environment":  model.FieldEnvironment,
	"env":          model.FieldEnvironment,
	"环境":           model.FieldEnvironment,
	"description":  model.FieldDescription,
	"desc":         model.FieldDescription,
	"body":         model.FieldDescription,
	"描述":           model.FieldDescription,
	"steps":        model.FieldSteps,
	"repro":        model.FieldSteps,
	"步骤":           model.FieldSteps,
	"复现步骤":         model.FieldSteps,
	"expected":     model.FieldExpected,
	"预期":           model.FieldExpected,
	"actual":       model.FieldActual,
	"实际":           model.FieldActual,
	"impact":       model.FieldImpact,
	"impact_scope": model.FieldImpact,
	"impactscope":  model.FieldImpact,
	"影响范围":         model.FieldImpact,
}

func NormalizeFields(input map[string]string) (map[string]string, []string) {
	out := make(map[string]string)
	ignored := make([]string, 0)
	for rawKey, rawValue := range input {
		key := strings.ToLower(strings.TrimSpace(rawKey))
		field, ok := fieldAliases[key]
		if !ok {
			ignored = append(ignored, rawKey)
			continue
		}
		value := strings.TrimSpace(rawValue)
		if value == "" {
			continue
		}
		out[field] = value
	}
	return out, ignored
}

func (s *Service) Intake(input IntakeInput) (IntakeResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.intakeLocked(input)
}

func (s *Service) intakeLocked(input IntakeInput) (IntakeResult, error) {
	fields, ignored := NormalizeFields(input.Fields)
	title := strings.TrimSpace(fields[model.FieldTitle])
	if title == "" {
		title = cleanTitle(input.Subject)
	}
	if title == "" {
		title = truncateRunes(strings.TrimSpace(input.Body), 42)
	}
	description := strings.TrimSpace(fields[model.FieldDescription])
	if description == "" {
		description = strings.TrimSpace(input.Body)
	}
	if title == "" && description == "" {
		return IntakeResult{}, fmt.Errorf("%w: subject, body or fields are required", model.ErrInvalid)
	}
	if input.From == "" {
		input.From = "unknown@local"
	}
	if input.Kind == "" {
		input.Kind = "email"
	}
	receivedAt := s.now()
	if input.ReceivedAt != nil && !input.ReceivedAt.IsZero() {
		receivedAt = input.ReceivedAt.UTC()
	}
	if input.MessageID != "" {
		for _, existing := range s.data.Emails {
			if existing.MessageID == input.MessageID {
				return IntakeResult{}, fmt.Errorf("%w: messageId %s already ingested", model.ErrConflict, input.MessageID)
			}
		}
	}

	key, basis := matching.Key(title, description)
	report, score, strategy := matching.FindDuplicate(s.data.Reports, title, description)
	emailID := newID("mail")
	sourceID := newID("src")
	now := s.now()
	source := model.Source{
		ID:         sourceID,
		Kind:       input.Kind,
		From:       input.From,
		Subject:    input.Subject,
		Body:       input.Body,
		MessageID:  input.MessageID,
		ReceivedAt: receivedAt,
		AddedAt:    now,
	}
	result := IntakeResult{
		EmailID:       emailID,
		SourceID:      sourceID,
		MergedFields:  []string{},
		SkippedFields: []string{},
		Conflicts:     []model.Conflict{},
		IgnoredFields: ignored,
	}

	if report == nil {
		report = &model.Report{
			ID:          newID("rep"),
			MatchKey:    key,
			MatchBasis:  basis,
			CreatedAt:   now,
			Fields:      make(map[string]*model.FieldState),
			Sources:     []model.Source{source},
			Conflicts:   []model.Conflict{},
			EvidenceIDs: []string{},
		}
		ensureFields(report)
		setEmailField(report, model.FieldTitle, title, sourceID, now)
		setEmailField(report, model.FieldDescription, description, sourceID, now)
		for _, name := range model.FieldOrder {
			if name == model.FieldTitle || name == model.FieldDescription {
				continue
			}
			if value := fields[name]; value != "" {
				setEmailField(report, name, value, sourceID, now)
			}
		}
		s.enrichLocked(report, false)
		s.data.Reports = append(s.data.Reports, report)
		result.Created = true
		result.ReportID = report.ID
		result.Title = title
		result.MatchKey = key
	} else {
		source.DuplicateScore = score
		source.DuplicateStrategy = strategy
		report.Sources = append(report.Sources, source)
		result.Duplicate = true
		result.ReportID = report.ID
		result.MatchScore = score
		result.Strategy = strategy
		result.Title = report.FieldValue(model.FieldTitle)
		result.MatchKey = report.MatchKey
		for _, name := range model.FieldOrder {
			value := fields[name]
			if value == "" {
				continue
			}
			merged, conflict := s.mergeFieldLocked(report, name, value, input.From, sourceID, "email")
			if merged {
				result.MergedFields = append(result.MergedFields, name)
			} else {
				result.SkippedFields = append(result.SkippedFields, name)
			}
			if conflict != nil {
				result.Conflicts = append(result.Conflicts, *conflict)
			}
		}
		for _, name := range result.MergedFields {
			if name == model.FieldTitle || name == model.FieldDescription {
				report.MatchKey, report.MatchBasis = matching.Key(report.FieldValue(model.FieldTitle), report.FieldValue(model.FieldDescription))
				break
			}
		}
		s.enrichLocked(report, false)
	}

	email := model.Email{
		ID:         emailID,
		ReportID:   report.ID,
		From:       input.From,
		Subject:    input.Subject,
		Body:       input.Body,
		MessageID:  input.MessageID,
		Fields:     cloneStringMap(fields),
		ReceivedAt: receivedAt,
		IngestedAt: now,
		Duplicate:  result.Duplicate,
		MatchScore: score,
		Strategy:   strategy,
	}
	s.data.Emails = append(s.data.Emails, email)
	reason := "intake"
	if result.Duplicate {
		reason = "intake_duplicate"
	}
	if err := s.commitLocked(report, reason, input.From); err != nil {
		return IntakeResult{}, err
	}
	result.Version = report.Version
	return result, nil
}

func setEmailField(report *model.Report, name, value, sourceID string, now time.Time) {
	field := report.Fields[name]
	if field == nil {
		field = &model.FieldState{}
		report.Fields[name] = field
	}
	field.Value = strings.TrimSpace(value)
	field.Source = "email"
	field.SourceID = sourceID
	field.Confirmed = false
	field.Locked = false
	field.UpdatedAt = now
}

func (s *Service) mergeFieldLocked(report *model.Report, name, value, actor, sourceID, sourceLabel string) (bool, *model.Conflict) {
	value = strings.TrimSpace(value)
	if value == "" || !model.IsField(name) {
		return false, nil
	}
	field := report.Fields[name]
	if field == nil {
		field = &model.FieldState{}
		report.Fields[name] = field
	}
	if field.Value != "" && (field.Value == value || (name == model.FieldTitle && matching.Normalize(field.Value) == matching.Normalize(value))) {
		return false, nil
	}
	if field.Locked {
		if field.Value == value {
			return false, nil
		}
		conflict := s.addConflictLocked(report, name, model.ConflictLocked, field.Value, value, field.Source, sourceLabel, sourceID, actor,
			"字段已人工锁定，后续邮件补充未覆盖当前值")
		return false, conflict
	}
	if field.Value == "" {
		field.Value = value
		field.Source = sourceLabel
		field.SourceID = sourceID
		field.Confirmed = false
		field.UpdatedAt = s.now()
		if field.Suggestion != nil {
			field.Suggestion.Status = model.SuggestionSuperseded
		}
		return true, nil
	}
	conflict := s.addConflictLocked(report, name, model.ConflictCompeting, field.Value, value, field.Source, sourceLabel, sourceID, actor,
		"仅合并缺项，已有值保持不变")
	return false, conflict
}

func (s *Service) addConflictLocked(report *model.Report, field, kind, existing, incoming, existingSource, incomingSource, sourceID, actor, note string) *model.Conflict {
	for i := range report.Conflicts {
		item := report.Conflicts[i]
		if item.Status == model.ConflictOpen && item.Field == field && item.IncomingValue == incoming && item.IncomingSourceID == sourceID {
			return &item
		}
	}
	conflict := model.Conflict{
		ID:               newID("cf"),
		Field:            field,
		Kind:             kind,
		ExistingValue:    existing,
		IncomingValue:    incoming,
		ExistingSource:   existingSource,
		IncomingSource:   incomingSource,
		IncomingSourceID: sourceID,
		Actor:            actor,
		Status:           model.ConflictOpen,
		CreatedAt:        s.now(),
		Note:             note,
	}
	report.Conflicts = append(report.Conflicts, conflict)
	return &conflict
}

func (s *Service) enrichLocked(report *model.Report, regenerate bool) {
	ensureFields(report)
	if regenerate {
		for _, name := range model.FieldOrder {
			field := report.Fields[name]
			if field == nil || field.Value != "" {
				continue
			}
			field.Suggestion = nil
		}
	}
	suggestions := s.enricher.Suggest(report, s.now())
	for name, suggestion := range suggestions {
		field := report.Fields[name]
		if field == nil || field.Value != "" {
			continue
		}
		if field.Suggestion != nil && field.Suggestion.Status == model.SuggestionPending {
			continue
		}
		if field.Suggestion != nil && field.Suggestion.Status == model.SuggestionRejected && !regenerate {
			continue
		}
		copy := suggestion
		field.Suggestion = &copy
	}
}

func cleanTitle(subject string) string {
	text := strings.TrimSpace(subject)
	for {
		changed := false
		lower := strings.ToLower(text)
		for _, prefix := range []string{"re:", "fw:", "fwd:", "回复:", "答复:", "转发:", "bug:", "bug：", "缺陷:", "缺陷：", "问题:", "问题："} {
			if strings.HasPrefix(lower, prefix) {
				text = strings.TrimSpace(text[len(prefix):])
				changed = true
				break
			}
		}
		if strings.HasPrefix(text, "[") {
			if end := strings.IndexByte(text, ']'); end > 0 && end < 20 {
				text = strings.TrimSpace(text[end+1:])
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return text
}

func truncateRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return string(runes[:limit]) + "…"
}
