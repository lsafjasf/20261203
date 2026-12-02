package service

import "storycards/internal/domain"

// SaveRoles persists the locally generated role catalog to its JSON file.
func (s *Service) SaveRoles(roles []domain.Role) error {
	return s.store.Save(RolesFile, roles)
}

// ListRoles loads the role catalog from its JSON file.
func (s *Service) ListRoles() ([]domain.Role, error) {
	var roles []domain.Role
	if err := s.store.Load(RolesFile, &roles); err != nil {
		return nil, err
	}
	return roles, nil
}
