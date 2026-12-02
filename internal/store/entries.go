package store

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"errortexts/internal/domain"
)

// EntryInput carries the editable fields of an error text entry. Recovery
// actions and the support ticket number are part of this input and therefore
// persisted in entries.json.
type EntryInput struct {
	ErrorCode      string                  `json:"errorCode"`
	ProcessID      string                  `json:"processId"`
	ProcessVersion int                     `json:"processVersion"`
	Locale         string                  `json:"locale"`
	Title          string                  `json:"title"`
	Message        string                  `json:"message"`
	UserNote       string                  `json:"userNote,omitempty"`
	Recovery       []domain.RecoveryAction `json:"recovery,omitempty"`
	SupportTicket  string                  `json:"supportTicket,omitempty"`
	Status         string                  `json:"status,omitempty"`
}

// BatchInput applies the same patch to every entry matching the selector.
// Entries flagged ManualOverride are skipped, never overwritten.
type BatchInput struct {
	ErrorCode      string   `json:"errorCode,omitempty"`
	ProcessID      string   `json:"processId,omitempty"`
	ProcessVersion int      `json:"processVersion,omitempty"`
	Locales        []string `json:"locales,omitempty"`
	Patch          struct {
		Title         string                  `json:"title,omitempty"`
		Message       string                  `json:"message,omitempty"`
		Recovery      []domain.RecoveryAction `json:"recovery,omitempty"`
		SupportTicket string                  `json:"supportTicket,omitempty"`
	} `json:"patch"`
	EditedBy string `json:"editedBy,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// BatchResult reports how many entries were updated versus protected.
type BatchResult struct {
	Updated            []string `json:"updated"`
	SkippedManual      []string `json:"skippedManualOverride"`
	SkippedNotMatching []string `json:"skippedNotMatching,omitempty"`
}

func (s *Store) validateProcessVersion(processID string, version int) error {
	for _, p := range s.Processes {
		if p.ID == processID && p.Version == version {
			return nil
		}
	}
	return fmt.Errorf("%w: process %s version %d", ErrNotFound, processID, version)
}

func (s *Store) validateErrorCode(code string) error {
	for _, ec := range s.ErrorCodes {
		if ec.Code == code {
			return nil
		}
	}
	return fmt.Errorf("%w: error code %s", ErrNotFound, code)
}

func (s *Store) findEntryIndex(code, processID string, version int, locale string) int {
	for i, e := range s.Entries {
		if e.ErrorCode == code && e.ProcessID == processID &&
			e.ProcessVersion == version && e.Locale == locale {
			return i
		}
	}
	return -1
}

// CreateEntry creates a draft entry uniquely keyed by
// (error code, process version, locale).
func (s *Store) CreateEntry(in EntryInput) (*domain.TextEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	in.ErrorCode = strings.TrimSpace(in.ErrorCode)
	in.ProcessID = strings.TrimSpace(in.ProcessID)
	in.Locale = strings.TrimSpace(in.Locale)
	if in.ErrorCode == "" || in.ProcessID == "" || in.Locale == "" {
		return nil, errors.New("errorCode, processId and locale are required")
	}
	if err := s.validateErrorCode(in.ErrorCode); err != nil {
		return nil, err
	}
	if err := s.validateProcessVersion(in.ProcessID, in.ProcessVersion); err != nil {
		return nil, err
	}
	if s.findEntryIndex(in.ErrorCode, in.ProcessID, in.ProcessVersion, in.Locale) >= 0 {
		return nil, fmt.Errorf("%w: entry for %s/%s@v%d/%s already exists",
			ErrConflict, in.ErrorCode, in.ProcessID, in.ProcessVersion, in.Locale)
	}
	status := in.Status
	if status == "" {
		status = domain.StatusDraft
	}
	now := time.Now().UTC()
	entry := domain.TextEntry{
		ID: s.nextID("ent"), ErrorCode: in.ErrorCode,
		ProcessID: in.ProcessID, ProcessVersion: in.ProcessVersion,
		Locale: in.Locale, Status: status,
		Title: in.Title, Message: in.Message, UserNote: in.UserNote,
		Recovery: in.Recovery, SupportTicket: in.SupportTicket,
		Revision: 1, CreatedAt: now, UpdatedAt: now,
	}
	entry.History = []domain.Revision{s.snapshot(&entry, "created", "", false)}
	s.Entries = append(s.Entries, entry)
	if err := s.persist(); err != nil {
		return nil, err
	}
	return &entry, nil
}

func (s *Store) snapshot(e *domain.TextEntry, note, editedBy string, manual bool) domain.Revision {
	recovery := append([]domain.RecoveryAction(nil), e.Recovery...)
	return domain.Revision{
		Revision: e.Revision, Status: e.Status, Title: e.Title,
		Message: e.Message, UserNote: e.UserNote, Recovery: recovery,
		SupportTicket: e.SupportTicket, ManualOverride: manual,
		EditedBy: editedBy, Note: note, At: time.Now().UTC(),
	}
}

// ManualUpdate applies a human edit. The entry is flagged ManualOverride so
// later batch runs cannot overwrite it. A historical revision is retained.
func (s *Store) ManualUpdate(id string, in EntryInput, editedBy string) (*domain.TextEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := s.entryIndexByID(id)
	if idx < 0 {
		return nil, fmt.Errorf("%w: entry %s", ErrNotFound, id)
	}
	entry := s.Entries[idx]
	entry.Title = in.Title
	entry.Message = in.Message
	entry.UserNote = in.UserNote
	entry.Recovery = in.Recovery
	entry.SupportTicket = in.SupportTicket
	entry.ManualOverride = true
	entry.NeedsReview = false
	entry.Revision++
	entry.UpdatedAt = time.Now().UTC()
	if in.Status != "" {
		entry.Status = in.Status
	}
	entry.History = append(entry.History, s.snapshot(&entry, "manual_update", editedBy, true))
	s.Entries[idx] = entry
	if err := s.persist(); err != nil {
		return nil, err
	}
	return &entry, nil
}

// Publish marks an entry published and keeps the prior state in history.
// Published copy is never deleted; archiving is the only way to retire it.
func (s *Store) Publish(id, editedBy string) (*domain.TextEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := s.entryIndexByID(id)
	if idx < 0 {
		return nil, fmt.Errorf("%w: entry %s", ErrNotFound, id)
	}
	entry := s.Entries[idx]
	entry.Status = domain.StatusPublished
	entry.NeedsReview = false
	entry.Revision++
	entry.UpdatedAt = time.Now().UTC()
	entry.History = append(entry.History, s.snapshot(&entry, "published", editedBy, entry.ManualOverride))
	s.Changelog = append(s.Changelog, ChangeRecord{
		ID: s.nextID("chg"), Type: "publish", EntryID: entry.ID,
		ProcessID: entry.ProcessID, ToVersion: entry.ProcessVersion, At: entry.UpdatedAt,
	})
	s.Entries[idx] = entry
	if err := s.persist(); err != nil {
		return nil, err
	}
	return &entry, nil
}

// Archive retires published copy while preserving its full history.
func (s *Store) Archive(id, editedBy string) (*domain.TextEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := s.entryIndexByID(id)
	if idx < 0 {
		return nil, fmt.Errorf("%w: entry %s", ErrNotFound, id)
	}
	entry := s.Entries[idx]
	entry.Status = domain.StatusArchived
	entry.Revision++
	entry.UpdatedAt = time.Now().UTC()
	entry.History = append(entry.History, s.snapshot(&entry, "archived", editedBy, entry.ManualOverride))
	s.Entries[idx] = entry
	if err := s.persist(); err != nil {
		return nil, err
	}
	return &entry, nil
}

func (s *Store) entryIndexByID(id string) int {
	for i, e := range s.Entries {
		if e.ID == id {
			return i
		}
	}
	return -1
}

// ListEntries returns entries ordered for stable display.
func (s *Store) ListEntries() []domain.TextEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.TextEntry, len(s.Entries))
	copy(out, s.Entries)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ErrorCode != out[j].ErrorCode {
			return out[i].ErrorCode < out[j].ErrorCode
		}
		if out[i].ProcessID != out[j].ProcessID {
			return out[i].ProcessID < out[j].ProcessID
		}
		if out[i].ProcessVersion != out[j].ProcessVersion {
			return out[i].ProcessVersion < out[j].ProcessVersion
		}
		return out[i].Locale < out[j].Locale
	})
	return out
}

// GetEntry returns one entry by id.
func (s *Store) GetEntry(id string) (*domain.TextEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.entryIndexByID(id)
	if idx < 0 {
		return nil, fmt.Errorf("%w: entry %s", ErrNotFound, id)
	}
	entry := s.Entries[idx]
	return &entry, nil
}
