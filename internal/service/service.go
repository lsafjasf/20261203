package service

import (
	"sort"
	"time"

	"specdiff/internal/model"
	"specdiff/internal/store"
)

type Service struct {
	store   *store.Store
	catalog *model.Catalog
	now     func() time.Time
}

func New(st *store.Store, catalog *model.Catalog) *Service {
	return &Service{
		store:   st,
		catalog: catalog,
		now:     func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) nowString() string {
	return s.now().Format(time.RFC3339Nano)
}

func (s *Service) Bootstrap() model.Bootstrap {
	runtime := s.store.Runtime()
	conclusions := s.store.Conclusions()
	conflicts := s.store.Conflicts()
	stats := model.Stats{Snapshots: len(s.store.Snapshots())}
	for _, conclusion := range conclusions {
		switch conclusion.State {
		case "active":
			stats.ActiveConclusions++
		case "expired":
			stats.ExpiredConclusions++
		}
	}
	for _, conflict := range conflicts {
		if conflict.State == "open" {
			stats.OpenConflicts++
		}
	}
	return model.Bootstrap{
		Source:         s.catalog.Source,
		ActiveSpecID:   runtime.ActiveSpecVersionID,
		Specs:          s.catalog.SpecVersions,
		Products:       s.catalog.Products,
		Baselines:      s.store.Baselines(),
		Runtime:        runtime,
		Stats:          stats,
		CandidateCount: len(s.catalog.DiffCandidates),
	}
}

func (s *Service) History(productID, baselineID string) []model.DiffSnapshot {
	snapshots := s.store.Snapshots()
	result := make([]model.DiffSnapshot, 0, len(snapshots))
	for _, snapshot := range snapshots {
		if productID != "" && snapshot.Context.ProductID != productID {
			continue
		}
		if baselineID != "" && snapshot.Context.BaselineID != baselineID {
			continue
		}
		result = append(result, snapshot)
	}
	sort.SliceStable(result, func(i, j int) bool {
		return result[i].CreatedAt > result[j].CreatedAt
	})
	return result
}

func (s *Service) specByID(id string) (model.SpecVersion, bool) {
	for _, spec := range s.catalog.SpecVersions {
		if spec.ID == id {
			return spec, true
		}
	}
	return model.SpecVersion{}, false
}

func (s *Service) productByID(id string) (model.Product, bool) {
	for _, product := range s.catalog.Products {
		if product.ID == id {
			return product, true
		}
	}
	return model.Product{}, false
}

func (s *Service) baselineSeed(id string) (model.BaselineSeed, bool) {
	for _, baseline := range s.catalog.Baselines {
		if baseline.ID == id {
			return baseline, true
		}
	}
	return model.BaselineSeed{}, false
}

func cloneValues(values model.FieldSet) model.FieldSet {
	result := make(model.FieldSet, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}

func (s *Service) activeSpec() (model.SpecVersion, bool) {
	return s.specByID(s.store.Runtime().ActiveSpecVersionID)
}

func fieldByKey(spec model.SpecVersion, key string) (model.FieldDef, bool) {
	for _, field := range spec.Fields {
		if field.Key == key {
			return field, true
		}
	}
	return model.FieldDef{}, false
}

func (s *Service) candidateFor(specID, productID, baselineID, fieldKey string) *model.DiffCandidate {
	for index := range s.catalog.DiffCandidates {
		candidate := s.catalog.DiffCandidates[index]
		if candidate.SpecVersionID != specID || candidate.ProductID != productID || candidate.FieldKey != fieldKey {
			continue
		}
		if candidate.BaselineID != "" && candidate.BaselineID != baselineID {
			continue
		}
		copy := candidate
		return &copy
	}
	return nil
}
