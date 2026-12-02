package service

import (
	"crypto/rand"
	"encoding/hex"
	"sort"
	"strings"
	"sync"
	"time"

	"defectreview/internal/mockenrich"
	"defectreview/internal/model"
	"defectreview/internal/store"
)

const (
	StatusNeedsReview = "needs_review"
	StatusConflict    = "conflict"
	StatusConfirmed   = "confirmed"
	StatusWithdrawn   = "withdrawn"
)

type Enricher interface {
	Suggest(report *model.Report, now time.Time) map[string]model.Suggestion
}

type Service struct {
	mu       sync.RWMutex
	store    *store.Store
	data     store.Data
	now      func() time.Time
	enricher Enricher
}

type Detail struct {
	Report      *model.Report      `json:"report"`
	Evidence    []model.Evidence   `json:"evidence"`
	Withdrawals []model.Withdrawal `json:"withdrawals"`
	Emails      []model.Email      `json:"emails"`
	Versions    []model.Version    `json:"versions"`
}

func New(dataDir string, seed bool) (*Service, error) {
	st := store.New(dataDir)
	if err := st.Ensure(); err != nil {
		return nil, err
	}
	hadData := st.Exists()
	data, err := st.Load()
	if err != nil {
		return nil, err
	}
	svc := &Service{
		store:    st,
		data:     *data,
		now:      func() time.Time { return time.Now().UTC() },
		enricher: mockenrich.Enricher{},
	}
	if !hadData {
		if seed {
			if err := svc.SeedDemo(); err != nil {
				return nil, err
			}
		} else if err := svc.persistEmpty(); err != nil {
			return nil, err
		}
	}
	return svc, nil
}

func (s *Service) SetClock(now func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = now
}

func (s *Service) DataDir() string { return s.store.Dir() }

func (s *Service) List(query, status string) ([]model.ReportSummary, model.Stats) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	needle := strings.ToLower(strings.TrimSpace(query))
	out := make([]model.ReportSummary, 0, len(s.data.Reports))
	var stats model.Stats
	for _, report := range s.data.Reports {
		if status != "" && report.Status != status {
			continue
		}
		if needle != "" && !reportMatches(report, needle) {
			continue
		}
		out = append(out, report.Summary())
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	for _, report := range s.data.Reports {
		stats.Reports++
		switch report.Status {
		case StatusNeedsReview:
			stats.NeedsReview++
		case StatusConfirmed:
			stats.Confirmed++
		case StatusWithdrawn:
			stats.Withdrawn++
		}
		if report.ActiveSources() > 1 {
			stats.Duplicates++
		}
		stats.OpenConflicts += report.OpenConflicts()
	}
	stats.Versions = len(s.data.Versions)
	stats.Evidence = len(s.data.Evidence)
	stats.Withdrawals = len(s.data.Withdrawals)
	return out, stats
}

func reportMatches(report *model.Report, needle string) bool {
	values := []string{
		report.ID,
		report.MatchKey,
		report.FieldValue(model.FieldTitle),
		report.FieldValue(model.FieldComponent),
		report.FieldValue(model.FieldSeverity),
		report.FieldValue(model.FieldImpact),
	}
	for _, source := range report.Sources {
		values = append(values, source.From, source.Subject, source.Body)
	}
	for _, value := range values {
		if strings.Contains(strings.ToLower(value), needle) {
			return true
		}
	}
	return false
}

func (s *Service) Get(id string) (*Detail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	report := s.findReportLocked(id)
	if report == nil {
		return nil, model.ErrNotFound
	}
	detail := &Detail{
		Report:      model.CloneReport(report),
		Evidence:    make([]model.Evidence, 0),
		Withdrawals: make([]model.Withdrawal, 0),
		Emails:      make([]model.Email, 0),
		Versions:    make([]model.Version, 0),
	}
	for _, item := range s.data.Evidence {
		if item.ReportID == id {
			detail.Evidence = append(detail.Evidence, item)
		}
	}
	for _, item := range s.data.Withdrawals {
		if item.ReportID == id {
			detail.Withdrawals = append(detail.Withdrawals, item)
		}
	}
	for _, item := range s.data.Emails {
		if item.ReportID == id {
			detail.Emails = append(detail.Emails, item)
		}
	}
	for _, item := range s.data.Versions {
		if item.ReportID != id {
			continue
		}
		item.Snapshot = model.ReportSnapshot{}
		detail.Versions = append(detail.Versions, item)
	}
	sort.SliceStable(detail.Versions, func(i, j int) bool {
		return detail.Versions[i].Number > detail.Versions[j].Number
	})
	return detail, nil
}

func (s *Service) Version(id string) (*model.Version, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.data.Versions {
		if s.data.Versions[i].ID == id {
			item := s.data.Versions[i]
			item.Snapshot = model.CloneSnapshot(item.Snapshot)
			return &item, nil
		}
	}
	return nil, model.ErrNotFound
}

func (s *Service) findReportLocked(id string) *model.Report {
	for _, report := range s.data.Reports {
		if report.ID == id {
			return report
		}
	}
	return nil
}

func (s *Service) persistEmpty() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.Reports == nil {
		s.data.Reports = []*model.Report{}
	}
	return s.persistLocked()
}

func (s *Service) persistLocked() error {
	if err := s.store.SaveReports(s.data.Reports); err != nil {
		return err
	}
	if err := s.store.SaveEmails(s.data.Emails); err != nil {
		return err
	}
	if err := s.store.SaveVersions(s.data.Versions); err != nil {
		return err
	}
	if err := s.store.SaveEvidence(s.data.Evidence); err != nil {
		return err
	}
	return s.store.SaveWithdrawals(s.data.Withdrawals)
}

func (s *Service) commitLocked(report *model.Report, reason, actor string) error {
	if actor == "" {
		actor = "anonymous"
	}
	if report.CreatedAt.IsZero() {
		report.CreatedAt = s.now()
	}
	s.refreshStatusLocked(report)
	report.Version++
	report.UpdatedAt = s.now()
	report.LastActor = actor
	version := model.Version{
		ID:        newID("ver"),
		ReportID:  report.ID,
		Number:    report.Version,
		Reason:    reason,
		Actor:     actor,
		CreatedAt: s.now(),
		Snapshot:  model.Snapshot(report),
	}
	s.data.Versions = append(s.data.Versions, version)
	return s.persistLocked()
}

func (s *Service) refreshStatusLocked(report *model.Report) {
	switch {
	case report.ActiveSources() == 0:
		report.Status = StatusWithdrawn
	case report.OpenConflicts() > 0:
		report.Status = StatusConflict
	case report.MissingRequired() > 0, report.PendingSuggestions() > 0, report.Unconfirmed() > 0:
		report.Status = StatusNeedsReview
	default:
		report.Status = StatusConfirmed
	}
}

func newID(prefix string) string {
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return prefix + "_" + time.Now().UTC().Format("20060102150405.000000000")
	}
	return prefix + "_" + hex.EncodeToString(raw[:])
}

func ensureFields(report *model.Report) {
	if report.Fields == nil {
		report.Fields = make(map[string]*model.FieldState)
	}
	now := report.CreatedAt
	for _, name := range model.FieldOrder {
		if report.Fields[name] == nil {
			report.Fields[name] = &model.FieldState{UpdatedAt: now}
		}
	}
}

func cloneStringMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}
