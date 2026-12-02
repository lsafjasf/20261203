package service

import (
	"errors"

	"configservice/internal/domain"
	"configservice/internal/store"
)

// SeedIfEmpty loads an initial dependency chain on first startup. Existing
// data files are never overwritten.
func (s *Service) SeedIfEmpty() error {
	existing := map[string]*domain.ConfigItem{}
	if err := s.store.Read(itemsFile, &existing); err != nil {
		return err
	}
	if len(existing) > 0 {
		return nil
	}

	now := domain.NowUTC()
	items := map[string]*domain.ConfigItem{
		"feature.flag": {
			Key: "feature.flag", CurrentValue: "on", DefaultValue: "on",
			ValueType: "bool", DependsOn: nil, Description: "top-level feature gate",
			StartupImpact: true, PermissionScope: "", Compatibility: "none",
			Version: 1, UpdatedAt: now,
		},
		"auth.mode": {
			Key: "auth.mode", CurrentValue: "oauth2", DefaultValue: "oauth2",
			ValueType: "string", DependsOn: []string{"feature.flag"},
			Description:   "authentication strategy selected when the feature is enabled",
			StartupImpact: true, PermissionScope: "network", Compatibility: "guarded",
			Version: 1, UpdatedAt: now,
		},
		"storage.backend": {
			Key: "storage.backend", CurrentValue: "local", DefaultValue: "local",
			ValueType: "string", DependsOn: []string{"auth.mode"},
			Description:   "persistence backend; local needs filesystem access, s3 needs network",
			StartupImpact: false, PermissionScope: "filesystem", Compatibility: "partial",
			Version: 1, UpdatedAt: now,
		},
		"worker.parallelism": {
			Key: "worker.parallelism", CurrentValue: "4", DefaultValue: "4",
			ValueType: "int", DependsOn: []string{"storage.backend"},
			Description:   "number of background workers derived from the storage backend",
			StartupImpact: false, PermissionScope: "", Compatibility: "none",
			Version: 1, UpdatedAt: now,
		},
		"telemetry.level": {
			Key: "telemetry.level", CurrentValue: "basic", DefaultValue: "basic",
			ValueType: "string", DependsOn: []string{"feature.flag"},
			Description:   "telemetry verbosity; full level changes outbound data shape",
			StartupImpact: false, PermissionScope: "network", Compatibility: "breaking",
			Version: 1, UpdatedAt: now,
		},
	}

	versions := map[string][]*domain.ItemVersion{}
	for key, item := range items {
		versions[key] = []*domain.ItemVersion{{
			Version: item.Version, Value: item.CurrentValue,
			DefaultValue: item.DefaultValue, DependsOn: append([]string(nil), item.DependsOn...),
			ChangedAt: now, ChangeSummary: "seeded initial version",
		}}
	}

	if err := s.store.Write(itemsFile, items); err != nil {
		return err
	}
	if err := s.store.Write(versionsFile, versions); err != nil {
		return err
	}
	return s.store.Write(acceptanceFile, []*domain.Acceptance{})
}

// IsEmptyStore reports whether no seed has run yet.
func IsEmptyStore(err error) bool { return errors.Is(err, store.ErrNotFound) }
