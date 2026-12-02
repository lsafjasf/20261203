package gateway

import (
	"encoding/json"
	"os"

	"modelgateway/internal/model"
)

func (s *Store) ensureManualFile() error {
	if _, err := os.Stat(s.manualPath()); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return s.writeManualLocked([]model.ManualItem{})
}

func (s *Store) readManual() ([]model.ManualItem, error) {
	raw, err := os.ReadFile(s.manualPath())
	if err != nil {
		return nil, err
	}
	var items []model.ManualItem
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) writeManualLocked(items []model.ManualItem) error {
	payload, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.manualPath() + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.manualPath())
}

// EnqueueManual appends a request that requires human handling.
func (s *Store) EnqueueManual(item model.ManualItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	items, err := s.readManual()
	if err != nil {
		return err
	}
	for i := range items {
		if items[i].RequestID == item.RequestID {
			items[i] = item
			return s.writeManualLocked(items)
		}
	}
	items = append(items, item)
	return s.writeManualLocked(items)
}

// ListManual returns the full manual queue, unresolved entries first.
func (s *Store) ListManual() ([]model.ManualItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readManual()
}

// ResolveManual marks a queued request as handled by an operator.
func (s *Store) ResolveManual(requestID, note string) (*model.ManualItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	items, err := s.readManual()
	if err != nil {
		return nil, err
	}
	now := timeNow()
	for i := range items {
		if items[i].RequestID == requestID {
			items[i].Resolved = true
			items[i].ResolvedNote = note
			items[i].ResolvedAt = &now
			if err := s.writeManualLocked(items); err != nil {
				return nil, err
			}
			return &items[i], nil
		}
	}
	return nil, os.ErrNotExist
}
