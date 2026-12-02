// Package service orchestrates configuration items, dependency analysis,
// human acceptances and rollback, persisting everything to JSON files.
package service

import (
	"errors"
	"fmt"

	"configservice/internal/domain"
	"configservice/internal/graph"
	"configservice/internal/impact"
	"configservice/internal/mock"
	"configservice/internal/store"
)

const (
	itemsFile        = "items.json"
	versionsFile     = "versions.json"
	acceptanceFile   = "acceptances.json"
	rollbackFile     = "rollbacks.json"
	latestReportFile = "impact-latest.json"
	reportsFile      = "impact-reports.json"
)

var (
	// ErrItemNotFound indicates an unknown configuration key.
	ErrItemNotFound = errors.New("config item not found")
	// ErrNoChange indicates the submitted update matches the current state.
	ErrNoChange = errors.New("no fields changed")
)

// Service is the application facade shared by the HTTP layer and tests.
type Service struct {
	store       *store.Store
	analyzer    *impact.Analyzer
	testDataDir string
}

// New wires the store, mock simulator and impact analyzer together.
func New(st *store.Store) *Service {
	return &Service{
		store:    st,
		analyzer: impact.NewAnalyzer(mock.NewSimulator()),
	}
}

// Items returns a snapshot copy of all config items.
func (s *Service) Items() (map[string]*domain.ConfigItem, error) {
	items := map[string]*domain.ConfigItem{}
	if err := s.store.Read(itemsFile, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// Item returns one config item.
func (s *Service) Item(key string) (*domain.ConfigItem, error) {
	items, err := s.Items()
	if err != nil {
		return nil, err
	}
	item, ok := items[key]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrItemNotFound, key)
	}
	return item, nil
}

// UpdateRequest carries the fields a caller wants to change.
type UpdateRequest struct {
	Key          string
	CurrentValue *string
	DefaultValue *string
	DependsOn    *[]string
	Reason       string
}

// UpdateResult returns the updated item and the freshly recomputed impact.
type UpdateResult struct {
	Item   *domain.ConfigItem `json:"item"`
	Report *impact.Report     `json:"report"`
}

// Update applies a configuration change, appends a version snapshot and
// recomputes impact along the dependency graph in one locked transaction.
func (s *Service) Update(req UpdateRequest) (*UpdateResult, error) {
	s.store.Lock()
	defer s.store.Unlock()

	items := map[string]*domain.ConfigItem{}
	if err := s.store.ReadLocked(itemsFile, &items); err != nil {
		return nil, err
	}
	item, ok := items[req.Key]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrItemNotFound, req.Key)
	}

	previous := *item
	changed := []string{}
	if req.CurrentValue != nil && *req.CurrentValue != item.CurrentValue {
		item.CurrentValue = *req.CurrentValue
		changed = append(changed, "currentValue")
	}
	if req.DefaultValue != nil && *req.DefaultValue != item.DefaultValue {
		item.DefaultValue = *req.DefaultValue
		changed = append(changed, "defaultValue")
	}
	if req.DependsOn != nil && !sameStringSet(*req.DependsOn, item.DependsOn) {
		item.DependsOn = append([]string(nil), *req.DependsOn...)
		changed = append(changed, "dependsOn")
	}
	if len(changed) == 0 {
		return nil, ErrNoChange
	}

	item.Version++
	item.UpdatedAt = domain.NowUTC()

	versions := map[string][]*domain.ItemVersion{}
	if err := s.store.ReadLocked(versionsFile, &versions); err != nil {
		return nil, err
	}
	versions[req.Key] = append(versions[req.Key], &domain.ItemVersion{
		Version:       item.Version,
		Value:         item.CurrentValue,
		DefaultValue:  item.DefaultValue,
		DependsOn:     append([]string(nil), item.DependsOn...),
		ChangedAt:     item.UpdatedAt,
		ChangeSummary: summarizeChange(changed, &previous, item),
	})

	g := graph.Build(items)
	if _, err := g.TopoSort(); err != nil {
		return nil, fmt.Errorf("refusing change: %w", err)
	}

	rootChange := impact.RootChange{Key: req.Key, ChangedFields: changed}
	if req.DefaultValue != nil {
		rootChange.CandidateDefault = item.DefaultValue
	}
	report := s.analyzer.Analyze(g, []impact.RootChange{rootChange}, "config-update")

	if err := s.store.WriteLocked(itemsFile, items); err != nil {
		return nil, err
	}
	if err := s.store.WriteLocked(versionsFile, versions); err != nil {
		return nil, err
	}
	if err := s.persistReportLocked(report); err != nil {
		return nil, err
	}

	return &UpdateResult{Item: item, Report: report}, nil
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, v := range a {
		seen[v]++
	}
	for _, v := range b {
		seen[v]--
		if seen[v] < 0 {
			return false
		}
	}
	return true
}

func summarizeChange(changed []string, before, after *domain.ConfigItem) string {
	return fmt.Sprintf("changed %v: value %q->%q default %q->%q deps %v->%v",
		changed, before.CurrentValue, after.CurrentValue,
		before.DefaultValue, after.DefaultValue, before.DependsOn, after.DependsOn)
}

// Recompute recomputes impact for one or more root items without mutating
// configuration values. Used when dependencies or defaults change elsewhere.
func (s *Service) Recompute(rootKeys []string, trigger string) (*impact.Report, error) {
	s.store.Lock()
	defer s.store.Unlock()

	items := map[string]*domain.ConfigItem{}
	if err := s.store.ReadLocked(itemsFile, &items); err != nil {
		return nil, err
	}
	for _, key := range rootKeys {
		if _, ok := items[key]; !ok {
			return nil, fmt.Errorf("%w: %s", ErrItemNotFound, key)
		}
	}
	g := graph.Build(items)
	if _, err := g.TopoSort(); err != nil {
		return nil, err
	}
	changes := make([]impact.RootChange, 0, len(rootKeys))
	for _, key := range rootKeys {
		changes = append(changes, impact.RootChange{
			Key:              key,
			ChangedFields:    []string{"recompute"},
			CandidateDefault: items[key].DefaultValue,
		})
	}
	report := s.analyzer.Analyze(g, changes, trigger)
	if err := s.persistReportLocked(report); err != nil {
		return nil, err
	}
	return report, nil
}

func (s *Service) persistReportLocked(report *impact.Report) error {
	reports := []*impact.Report{}
	if err := s.store.ReadLocked(reportsFile, &reports); err != nil {
		return err
	}
	reports = append(reports, report)
	if len(reports) > 50 {
		reports = reports[len(reports)-50:]
	}
	if err := s.store.WriteLocked(reportsFile, reports); err != nil {
		return err
	}
	return s.store.WriteLocked(latestReportFile, report)
}

// LatestReport returns the most recently computed impact report.
func (s *Service) LatestReport() (*impact.Report, error) {
	report := &impact.Report{}
	if err := s.store.Read(latestReportFile, report); err != nil {
		return nil, err
	}
	if report.ID == "" {
		return nil, store.ErrNotFound
	}
	return report, nil
}

// Versions returns the version history of one config item.
func (s *Service) Versions(key string) ([]*domain.ItemVersion, error) {
	versions := map[string][]*domain.ItemVersion{}
	if err := s.store.Read(versionsFile, &versions); err != nil {
		return nil, err
	}
	return versions[key], nil
}
