package service

import (
	"fmt"

	"configservice/internal/domain"
	"configservice/internal/store"
)

// AcceptRequest captures a human accepting an item revision's risk.
type AcceptRequest struct {
	ItemKey    string
	AcceptedBy string
	Reason     string
}

// Accept records an acceptance against the item's current version.
// Acceptances persist across impact recomputations.
func (s *Service) Accept(req AcceptRequest) (*domain.Acceptance, error) {
	items, err := s.Items()
	if err != nil {
		return nil, err
	}
	item, ok := items[req.ItemKey]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrItemNotFound, req.ItemKey)
	}

	acceptances := []*domain.Acceptance{}
	acceptance := &domain.Acceptance{
		ID:          fmt.Sprintf("acc-%d", domain.NowUTCNano()),
		ItemKey:     req.ItemKey,
		ItemVersion: item.Version,
		AcceptedBy:  req.AcceptedBy,
		Reason:      req.Reason,
		AcceptedAt:  domain.NowUTC(),
	}

	s.store.Lock()
	defer s.store.Unlock()
	err = func() error {
		if readErr := s.store.ReadLocked(acceptanceFile, &acceptances); readErr != nil {
			return readErr
		}
		acceptances = append(acceptances, acceptance)
		return s.store.WriteLocked(acceptanceFile, acceptances)
	}()
	if err != nil {
		return nil, err
	}
	return acceptance, nil
}

// RevertAcceptance marks an acceptance as withdrawn. The record is retained for
// audit instead of being deleted, and can target an older item revision.
func (s *Service) RevertAcceptance(id string) (*domain.Acceptance, error) {
	acceptances := []*domain.Acceptance{}
	var target *domain.Acceptance
	err := s.store.WithWrite(acceptanceFile, &acceptances, func() error {
		if readErr := s.store.ReadLocked(acceptanceFile, &acceptances); readErr != nil {
			return readErr
		}
		for _, acceptance := range acceptances {
			if acceptance.ID == id {
				if acceptance.Reverted {
					return fmt.Errorf("acceptance %s already reverted", id)
				}
				acceptance.Reverted = true
				acceptance.RevertedAt = domain.NowUTC()
				target = acceptance
				return nil
			}
		}
		return fmt.Errorf("%w: acceptance %s", store.ErrNotFound, id)
	})
	if err != nil {
		return nil, err
	}
	return target, nil
}

// Acceptances returns all acceptance records, including reverted ones.
func (s *Service) Acceptances() ([]*domain.Acceptance, error) {
	acceptances := []*domain.Acceptance{}
	if err := s.store.Read(acceptanceFile, &acceptances); err != nil {
		return nil, err
	}
	return acceptances, nil
}

// ActiveAcceptance reports whether an item's current version is accepted.
func (s *Service) ActiveAcceptance(itemKey string, version int) (*domain.Acceptance, bool, error) {
	acceptances, err := s.Acceptances()
	if err != nil {
		return nil, false, err
	}
	for _, acceptance := range acceptances {
		if acceptance.ItemKey == itemKey && acceptance.ItemVersion == version && !acceptance.Reverted {
			return acceptance, true, nil
		}
	}
	return nil, false, nil
}
