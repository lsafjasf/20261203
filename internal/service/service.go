// Package service implements the content-safety appeal business rules on top
// of the JSON store and the local mock detector: binding to original output /
// rule version / hit fragments, partial-only appeal submission, CAS single
// final decision under concurrency, version rollback without history rewrite,
// and appeal-approval revocation of only the corresponding rules.
package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"appealguard/internal/domain"
	"appealguard/internal/moderation"
	"appealguard/internal/store"
)

// Service is the application facade used by the HTTP layer and tests.
type Service struct {
	store *store.Store
	mock  *moderation.Mock
	now   func() time.Time
}

// New creates a Service.
func New(st *store.Store, mock *moderation.Mock) *Service {
	return &Service{store: st, mock: mock, now: time.Now}
}

// Store exposes the underlying store (read-only convenience for handlers).
func (s *Service) Store() *store.Store { return s.store }

// Mock exposes the local mock (catalog / scan).
func (s *Service) Mock() *moderation.Mock { return s.mock }

// Catalog returns the mock-provided category catalog.
func (s *Service) Catalog() []domain.Category { return s.mock.Categories }

// RuleView is the read model for the rules page.
type RuleView struct {
	Catalog        *domain.RulesFile            `json:"catalog"`
	ActiveVersion  string                       `json:"activeVersion"`
	EffectiveRules []domain.Rule                `json:"effectiveRules"`
	Revocations    map[string]domain.Revocation `json:"revocations"`
	Rollbacks      []domain.RollbackRecord      `json:"rollbacks"`
}

// RulesView builds the current rule view from persisted state.
func (s *Service) RulesView() (*RuleView, error) {
	rf := s.store.Rules()
	var view RuleView
	err := s.store.View(func(st *domain.State) error {
		view = RuleView{
			Catalog:       rf,
			ActiveVersion: st.ActiveRuleVersion,
			Revocations:   st.Revocations,
			Rollbacks:     append([]domain.RollbackRecord(nil), st.Rollbacks...),
		}
		view.EffectiveRules = moderation.EffectiveRules(rf, st.ActiveRuleVersion, st.Revocations)
		return nil
	})
	return &view, err
}

// ScanRequest is a dry-run mock scan (no persistence).
type ScanRequest struct {
	Text        string `json:"text"`
	RuleVersion string `json:"ruleVersion"`
}

// Scan runs the local mock against text without storing anything. When
// ruleVersion is empty the active version is used, with appeal revocations
// applied (so a revoked rule no longer fires).
func (s *Service) Scan(req ScanRequest) ([]domain.HitFragment, string, error) {
	text := req.Text
	if strings.TrimSpace(text) == "" {
		return nil, "", fmt.Errorf("%w: text is required", domain.ErrBadRequest)
	}
	rf := s.store.Rules()
	version := req.RuleVersion
	var rules []domain.Rule
	if version == "" {
		var active string
		_ = s.store.View(func(st *domain.State) error {
			active = st.ActiveRuleVersion
			rules = moderation.EffectiveRules(rf, active, st.Revocations)
			return nil
		})
		version = active
	} else {
		rv, err := moderation.Version(rf, version)
		if err != nil {
			return nil, "", err
		}
		rules = rv.Rules
	}
	hits := s.mock.Scan(text, version, rules)
	return hits, version, nil
}

// CreateOutputRequest creates and persists a frozen original moderation output.
type CreateOutputRequest struct {
	ContentID   string `json:"contentId"`
	Author      string `json:"author"`
	Title       string `json:"title"`
	Text        string `json:"text"`
	RuleVersion string `json:"ruleVersion"`
}

// CreateOutput scans the text with the local mock and writes the immutable
// original output record to JSON storage.
func (s *Service) CreateOutput(req CreateOutputRequest) (*domain.OriginalOutput, error) {
	if strings.TrimSpace(req.Text) == "" {
		return nil, fmt.Errorf("%w: text is required", domain.ErrBadRequest)
	}
	if strings.TrimSpace(req.ContentID) == "" {
		req.ContentID = "CONTENT-" + s.store.NextID("C")
	}
	rf := s.store.Rules()
	version := req.RuleVersion
	var rules []domain.Rule
	if version == "" {
		var active string
		if err := s.store.View(func(st *domain.State) error {
			active = st.ActiveRuleVersion
			rules = moderation.EffectiveRules(rf, active, st.Revocations)
			return nil
		}); err != nil {
			return nil, err
		}
		version = active
	} else {
		rv, err := moderation.Version(rf, version)
		if err != nil {
			return nil, err
		}
		rules = rv.Rules
	}

	hits := s.mock.Scan(req.Text, version, rules)
	if len(hits) == 0 {
		return nil, fmt.Errorf("%w: mock 未在文本中命中任何规则，无需建立拦截原输出", domain.ErrBadRequest)
	}

	out := &domain.OriginalOutput{
		ID:          s.store.NextID("OUT"),
		ContentID:   req.ContentID,
		Author:      orDefault(req.Author, "anonymous"),
		Title:       req.Title,
		Text:        req.Text,
		Decision:    domain.OutputBlocked,
		Detector:    domain.DetectorLocalMock,
		RuleVersion: version,
		Categories:  s.mock.CategoriesOf(hits),
		Hits:        hits,
		OutputHash:  moderation.HashOutput(req.Text, version, hits),
		CreatedAt:   s.now().UTC(),
	}
	if err := s.store.Update(func(st *domain.State) error {
		st.Outputs[out.ID] = out
		return nil
	}); err != nil {
		return nil, err
	}
	s.store.AppendAudit("output.created", out.Author, map[string]any{
		"outputId": out.ID, "contentId": out.ContentID,
		"ruleVersion": out.RuleVersion, "hitCount": len(out.Hits),
	})
	return out, nil
}

// GetOutput returns one original output.
func (s *Service) GetOutput(id string) (*domain.OriginalOutput, error) {
	var out *domain.OriginalOutput
	err := s.store.View(func(st *domain.State) error {
		o, ok := st.Outputs[id]
		if !ok {
			return fmt.Errorf("%w: original output %q", domain.ErrNotFound, id)
		}
		out = o
		return nil
	})
	return out, err
}

// ListOutputs returns all original outputs newest-first.
func (s *Service) ListOutputs() ([]*domain.OriginalOutput, error) {
	var out []*domain.OriginalOutput
	err := s.store.View(func(st *domain.State) error {
		out = make([]*domain.OriginalOutput, 0, len(st.Outputs))
		for _, o := range st.Outputs {
			out = append(out, o)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sortOutputsNewest(out)
	return out, nil
}

// GetAppeal returns one appeal.
func (s *Service) GetAppeal(id string) (*domain.Appeal, error) {
	var ap *domain.Appeal
	err := s.store.View(func(st *domain.State) error {
		a, ok := st.Appeals[id]
		if !ok {
			return fmt.Errorf("%w: appeal %q", domain.ErrNotFound, id)
		}
		ap = a
		return nil
	})
	return ap, err
}

// ListAppeals returns all appeals newest-first.
func (s *Service) ListAppeals() ([]*domain.Appeal, error) {
	var out []*domain.Appeal
	err := s.store.View(func(st *domain.State) error {
		out = make([]*domain.Appeal, 0, len(st.Appeals))
		for _, a := range st.Appeals {
			out = append(out, a)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sortAppealsNewest(out)
	return out, nil
}

// Audit returns the operator audit log.
func (s *Service) Audit(limit int) ([]domain.AuditEntry, error) {
	return s.store.ListAudit(limit)
}

// ReconstructText applies the validated fragment revisions to the original
// text using rune offsets. The stored fragment text is verified against the
// span before replacement, so bindings cannot drift.
func ReconstructText(original string, hits []domain.HitFragment, revisions []domain.Revision) (string, error) {
	runes := []rune(original)
	byID := make(map[string]domain.HitFragment, len(hits))
	for _, h := range hits {
		byID[h.ID] = h
	}
	type replacement struct {
		start, end int
		text       string
	}
	repls := make([]replacement, 0, len(revisions))
	for _, rev := range revisions {
		hit, ok := byID[rev.FragmentID]
		if !ok {
			return "", fmt.Errorf("%w: fragment %q is not bound to this output", domain.ErrBadRequest, rev.FragmentID)
		}
		if hit.Start < 0 || hit.End > len(runes) || hit.Start >= hit.End {
			return "", fmt.Errorf("%w: fragment %q offsets out of range", domain.ErrBadRequest, rev.FragmentID)
		}
		if string(runes[hit.Start:hit.End]) != hit.Text {
			return "", fmt.Errorf("%w: fragment %q span does not match bound original", domain.ErrBadRequest, rev.FragmentID)
		}
		repls = append(repls, replacement{hit.Start, hit.End, rev.Revised})
	}
	sort.SliceStable(repls, func(i, j int) bool { return repls[i].start < repls[j].start })
	var b strings.Builder
	prev := 0
	for _, r := range repls {
		if r.start < prev {
			return "", fmt.Errorf("%w: overlapping fragment edits", domain.ErrBadRequest)
		}
		b.WriteString(string(runes[prev:r.start]))
		b.WriteString(r.text)
		prev = r.end
	}
	b.WriteString(string(runes[prev:]))
	return b.String(), nil
}

func orDefault(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return strings.TrimSpace(v)
}
