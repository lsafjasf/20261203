package service

import (
	"errors"
	"fmt"
	"strings"

	"example.com/codexplain/internal/domain"
)

func (s *Service) UpgradeDependency(name, version string) (*domain.ImpactResult, error) {
	name = strings.TrimSpace(name)
	version = normalizeVersion(version)
	if name == "" || version == "" {
		return nil, errors.New("dependency name and version are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Snapshot == nil {
		return nil, errors.New("workspace has not been indexed")
	}
	old, ok := s.state.Snapshot.Dependencies.Dependencies[name]
	if !ok {
		return nil, fmt.Errorf("dependency %s is not present in the current snapshot", name)
	}
	if old.Version == version {
		return &domain.ImpactResult{
			Dependency: name, From: old.Version, To: version,
			Affected: []domain.ImpactReason{},
		}, nil
	}
	s.state.Overrides[name] = version
	rebuild, err := s.reindexLocked(fmt.Sprintf("依赖升级 %s %s→%s", name, old.Version, version))
	if err != nil {
		delete(s.state.Overrides, name)
		return nil, err
	}
	return &domain.ImpactResult{
		Dependency: name, From: old.Version, To: version,
		Affected: rebuild.Affected,
	}, nil
}
