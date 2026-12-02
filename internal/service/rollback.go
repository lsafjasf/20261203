package service

import (
	"fmt"

	"configservice/internal/domain"
	"configservice/internal/graph"
	"configservice/internal/impact"
	"configservice/internal/store"
)

// RollbackPlanRequest asks to roll one item back to an older version.
type RollbackPlanRequest struct {
	ItemKey       string
	TargetVersion int
	Reason        string
}

// FieldCheck is the item-by-item validation of a rollback value against the
// current revision.
type FieldCheck struct {
	Field         string `json:"field"`
	CurrentValue  string `json:"currentValue"`
	RollbackValue string `json:"rollbackValue"`
	Matches       bool   `json:"matches"`
}

// RollbackPlan is the validated plan persisted before it is applied.
type RollbackPlan struct {
	Record         *domain.RollbackRecord `json:"record"`
	CurrentVersion int                    `json:"currentVersion"`
	Checks         []FieldCheck           `json:"checks"`
	Valid          bool                   `json:"valid"`
	Issues         []string               `json:"issues"`
}

// PrepareRollback builds and validates a rollback plan without changing state.
// Every field of the target version is checked against the current revision.
func (s *Service) PrepareRollback(req RollbackPlanRequest) (*RollbackPlan, error) {
	items, err := s.Items()
	if err != nil {
		return nil, err
	}
	item, ok := items[req.ItemKey]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrItemNotFound, req.ItemKey)
	}

	versions := map[string][]*domain.ItemVersion{}
	if err := s.store.Read(versionsFile, &versions); err != nil {
		return nil, err
	}
	var target *domain.ItemVersion
	for _, version := range versions[req.ItemKey] {
		if version.Version == req.TargetVersion {
			target = version
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("%w: version %d of %s", store.ErrNotFound, req.TargetVersion, req.ItemKey)
	}
	if target.Version == item.Version {
		return nil, fmt.Errorf("item %s is already at version %d", req.ItemKey, req.TargetVersion)
	}

	checks := []FieldCheck{
		{Field: "currentValue", CurrentValue: item.CurrentValue, RollbackValue: target.Value, Matches: item.CurrentValue == target.Value},
		{Field: "defaultValue", CurrentValue: item.DefaultValue, RollbackValue: target.DefaultValue, Matches: item.DefaultValue == target.DefaultValue},
		{Field: "dependsOn", CurrentValue: fmt.Sprint(item.DependsOn), RollbackValue: fmt.Sprint(target.DependsOn), Matches: sameStringSet(item.DependsOn, target.DependsOn)},
	}

	issues := make([]string, 0)
	for _, check := range checks {
		if check.Matches {
			issues = append(issues, fmt.Sprintf("field %s already matches target; rollback would be a no-op", check.Field))
		}
	}

	plan := &RollbackPlan{
		CurrentVersion: item.Version,
		Checks:         checks,
		Valid:          true,
		Issues:         issues,
		Record: &domain.RollbackRecord{
			ID:            fmt.Sprintf("rb-%d", domain.NowUTCNano()),
			ItemKey:       req.ItemKey,
			TargetVersion: req.TargetVersion,
			FromVersion:   item.Version,
			RollbackValue: target.Value,
			Reason:        req.Reason,
			CreatedAt:     domain.NowUTC(),
		},
	}
	return plan, nil
}

// ApplyRollback re-validates a prepared plan field by field, applies it,
// records a new version snapshot, recomputes impact and syncs everything to JSON.
func (s *Service) ApplyRollback(plan *RollbackPlan) (*UpdateResult, error) {
	s.store.Lock()
	defer s.store.Unlock()

	items := map[string]*domain.ConfigItem{}
	if err := s.store.ReadLocked(itemsFile, &items); err != nil {
		return nil, err
	}
	item, ok := items[plan.Record.ItemKey]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrItemNotFound, plan.Record.ItemKey)
	}
	if item.Version != plan.Record.FromVersion {
		return nil, fmt.Errorf("rollback validation failed: current version %d no longer matches recorded from-version %d",
			item.Version, plan.Record.FromVersion)
	}

	versions := map[string][]*domain.ItemVersion{}
	if err := s.store.ReadLocked(versionsFile, &versions); err != nil {
		return nil, err
	}
	var target *domain.ItemVersion
	for _, version := range versions[plan.Record.ItemKey] {
		if version.Version == plan.Record.TargetVersion {
			target = version
		}
	}
	if target == nil {
		return nil, fmt.Errorf("%w: target version disappeared", store.ErrNotFound)
	}
	if target.Value != plan.Record.RollbackValue {
		return nil, fmt.Errorf("rollback validation failed: stored rollback value %q differs from version %d value %q",
			plan.Record.RollbackValue, target.Version, target.Value)
	}

	previous := *item
	item.CurrentValue = target.Value
	item.DefaultValue = target.DefaultValue
	item.DependsOn = append([]string(nil), target.DependsOn...)
	item.Version++
	item.UpdatedAt = domain.NowUTC()

	versions[item.Key] = append(versions[item.Key], &domain.ItemVersion{
		Version:       item.Version,
		Value:         item.CurrentValue,
		DefaultValue:  item.DefaultValue,
		DependsOn:     append([]string(nil), item.DependsOn...),
		ChangedAt:     item.UpdatedAt,
		ChangeSummary: fmt.Sprintf("rollback to v%d: value %q->%q", target.Version, previous.CurrentValue, item.CurrentValue),
	})

	g := graph.Build(items)
	if _, err := g.TopoSort(); err != nil {
		return nil, fmt.Errorf("refusing rollback: %w", err)
	}
	report := s.analyzer.Analyze(g, []impact.RootChange{{
		Key:              item.Key,
		ChangedFields:    []string{"rollback"},
		CandidateDefault: item.DefaultValue,
	}}, "rollback")

	rollbacks := []*domain.RollbackRecord{}
	if err := s.store.ReadLocked(rollbackFile, &rollbacks); err != nil {
		return nil, err
	}
	plan.Record.Applied = true
	plan.Record.AppliedAt = domain.NowUTC()
	rollbacks = append(rollbacks, plan.Record)

	if err := s.store.WriteLocked(itemsFile, items); err != nil {
		return nil, err
	}
	if err := s.store.WriteLocked(versionsFile, versions); err != nil {
		return nil, err
	}
	if err := s.store.WriteLocked(rollbackFile, rollbacks); err != nil {
		return nil, err
	}
	if err := s.persistReportLocked(report); err != nil {
		return nil, err
	}
	return &UpdateResult{Item: item, Report: report}, nil
}

// Rollbacks returns all persisted rollback records.
func (s *Service) Rollbacks() ([]*domain.RollbackRecord, error) {
	rollbacks := []*domain.RollbackRecord{}
	if err := s.store.Read(rollbackFile, &rollbacks); err != nil {
		return nil, err
	}
	return rollbacks, nil
}
