package briefing

import (
	"time"

	"briefing/internal/models"
)

// currentVersion looks up the live version of a source in the mock catalog.
func (s *Service) currentVersion(kind, id string) (int, bool) {
	switch kind {
	case "metric":
		m, ok := s.metrics[id]
		return m.Version, ok
	case "conclusion":
		c, ok := s.conclusions[id]
		return c.Version, ok
	case "decision":
		d, ok := s.decisions[id]
		return d.Version, ok
	default:
		return 0, false
	}
}

// markStale flags every source link whose captured version is older than
// the current catalog version.
func (s *Service) markStale(b *models.Briefing) {
	for i := range b.Sections {
		for j := range b.Sections[i].Sources {
			link := &b.Sections[i].Sources[j]
			if v, ok := s.currentVersion(link.Kind, link.ID); ok {
				link.Stale = v > link.Version
			}
		}
	}
}

// MarkStale is the exported wrapper used when reading a briefing back.
func (s *Service) MarkStale(b *models.Briefing) {
	s.markStale(b)
}

// BumpSource simulates an upstream source change (new version published).
func (s *Service) BumpSource(kind, id string) bool {
	switch kind {
	case "metric":
		if m, ok := s.metrics[id]; ok {
			m.Version++
			s.metrics[id] = m
			return true
		}
	case "conclusion":
		if c, ok := s.conclusions[id]; ok {
			c.Version++
			s.conclusions[id] = c
			return true
		}
	case "decision":
		if d, ok := s.decisions[id]; ok {
			d.Version++
			s.decisions[id] = d
			return true
		}
	}
	return false
}

// RefreshSource is the dependency-driven update path. It bumps the given
// source, then regenerates only the unlocked paragraphs that depend on it.
// Locked paragraphs are preserved verbatim and reported as skipped.
func (s *Service) RefreshSource(kind, id string) (*models.Briefing, models.StaleReport, error) {
	report := models.StaleReport{SourceKind: kind, SourceID: id}
	if !s.BumpSource(kind, id) {
		return nil, report, ErrUnknownSource
	}

	b, err := s.store.Get()
	if err != nil {
		return nil, report, err
	}

	affected := map[string]bool{}
	for _, sec := range b.Sections {
		for _, link := range sec.Sources {
			if link.Kind == kind && link.ID == id {
				affected[sec.ID] = true
				break
			}
		}
	}
	for id := range affected {
		report.AffectedSections = append(report.AffectedSections, id)
	}

	// Re-resolve from the dependency graph so refreshed paragraphs reflect
	// the metric/conclusion/decision links currently captured in the doc.
	req := s.selectionFromBriefing(b)
	sel := s.resolve(req)
	regenerated := map[string]models.Section{}
	for _, sec := range s.buildAllSections(sel) {
		regenerated[sec.ID] = sec
	}

	updated, err := s.store.Mutate(func(b *models.Briefing) error {
		for i := range b.Sections {
			sec := &b.Sections[i]
			if !affected[sec.ID] {
				continue
			}
			if sec.Locked {
				report.SkippedLocked = append(report.SkippedLocked, sec.ID)
				continue
			}
			if fresh, ok := regenerated[sec.ID]; ok {
				fresh.Order = sec.Order
				fresh.Locked = sec.Locked
				b.Sections[i] = fresh
				report.Refreshed = append(report.Refreshed, sec.ID)
			}
		}
		s.markStale(b)
		b.UpdatedAt = time.Now().Format(time.RFC3339)
		return nil
	})
	if err != nil {
		return nil, report, err
	}
	return updated, report, nil
}

// selectionFromBriefing reconstructs the original selection by reading the
// metric and conclusion source links stored on the paragraphs.
func (s *Service) selectionFromBriefing(b *models.Briefing) models.GenerateRequest {
	metricSet := map[string]bool{}
	conclusionSet := map[string]bool{}
	for _, sec := range b.Sections {
		for _, link := range sec.Sources {
			switch link.Kind {
			case "metric":
				metricSet[link.ID] = true
			case "conclusion":
				conclusionSet[link.ID] = true
			}
		}
	}
	req := models.GenerateRequest{}
	for id := range metricSet {
		req.MetricIDs = append(req.MetricIDs, id)
	}
	for id := range conclusionSet {
		req.ConclusionIDs = append(req.ConclusionIDs, id)
	}
	return req
}

// buildAllSections produces the five standard paragraphs for a selection.
func (s *Service) buildAllSections(sel selection) []models.Section {
	return []models.Section{
		s.goalSection(sel),
		s.resultSection(sel),
		s.riskSection(sel),
		s.ownerSection(sel),
		s.decisionSection(sel),
	}
}
