package service

import (
	"sort"
	"time"

	"defectreview/internal/model"
)

type ExportBundle struct {
	GeneratedAt time.Time          `json:"generatedAt"`
	Report      *model.Report      `json:"report"`
	Versions    []model.Version    `json:"versions"`
	Evidence    []model.Evidence   `json:"evidence"`
	Withdrawals []model.Withdrawal `json:"withdrawals"`
	Emails      []model.Email      `json:"emails"`
}

func (s *Service) Export(reportID string) (*ExportBundle, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	report := s.findReportLocked(reportID)
	if report == nil {
		return nil, model.ErrNotFound
	}
	bundle := &ExportBundle{
		GeneratedAt: s.now(),
		Report:      model.CloneReport(report),
		Versions:    make([]model.Version, 0),
		Evidence:    make([]model.Evidence, 0),
		Withdrawals: make([]model.Withdrawal, 0),
		Emails:      make([]model.Email, 0),
	}
	for _, version := range s.data.Versions {
		if version.ReportID != reportID {
			continue
		}
		version.Snapshot = model.CloneSnapshot(version.Snapshot)
		bundle.Versions = append(bundle.Versions, version)
	}
	sort.SliceStable(bundle.Versions, func(i, j int) bool {
		return bundle.Versions[i].Number < bundle.Versions[j].Number
	})
	for _, item := range s.data.Evidence {
		if item.ReportID == reportID {
			bundle.Evidence = append(bundle.Evidence, item)
		}
	}
	for _, item := range s.data.Withdrawals {
		if item.ReportID == reportID {
			bundle.Withdrawals = append(bundle.Withdrawals, item)
		}
	}
	for _, item := range s.data.Emails {
		if item.ReportID == reportID {
			bundle.Emails = append(bundle.Emails, item)
		}
	}
	return bundle, nil
}
