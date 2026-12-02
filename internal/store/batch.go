package store

import (
	"time"

	"errortexts/internal/domain"
)

// BatchUpdate patches every entry matched by the selector. Human-edited
// entries (ManualOverride) are reported as skipped and left untouched, so a
// bulk job can never clobber manual work.
func (s *Store) BatchUpdate(in BatchInput) (BatchResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	result := BatchResult{}
	localeSet := map[string]bool{}
	for _, loc := range in.Locales {
		localeSet[loc] = true
	}
	now := time.Now().UTC()
	for i := range s.Entries {
		entry := s.Entries[i]
		if in.ErrorCode != "" && entry.ErrorCode != in.ErrorCode {
			continue
		}
		if in.ProcessID != "" && entry.ProcessID != in.ProcessID {
			continue
		}
		if in.ProcessVersion != 0 && entry.ProcessVersion != in.ProcessVersion {
			continue
		}
		if len(localeSet) > 0 && !localeSet[entry.Locale] {
			continue
		}
		if entry.ManualOverride {
			result.SkippedManual = append(result.SkippedManual, entry.ID)
			continue
		}
		if in.Patch.Title != "" {
			entry.Title = in.Patch.Title
		}
		if in.Patch.Message != "" {
			entry.Message = in.Patch.Message
		}
		if in.Patch.Recovery != nil {
			entry.Recovery = in.Patch.Recovery
		}
		if in.Patch.SupportTicket != "" {
			entry.SupportTicket = in.Patch.SupportTicket
		}
		entry.Revision++
		entry.UpdatedAt = now
		entry.History = append(entry.History, s.snapshot(&entry, "batch:"+in.Reason, in.EditedBy, false))
		s.Entries[i] = entry
		result.Updated = append(result.Updated, entry.ID)
	}
	if err := s.persist(); err != nil {
		return result, err
	}
	return result, nil
}

// UpdateProcess releases a new version of a support process. Existing
// entries stay bound to the old version (history is preserved), and every
// published/draft entry for that process is flagged NeedsReview so the
// copy gets re-audited for the new process version.
func (s *Store) UpdateProcess(id, name, description, reason string) (*domain.Process, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	current, err := s.CurrentProcessVersion(id)
	if err != nil {
		return nil, err
	}
	newVersion := current.Version + 1
	process := domain.Process{
		ID: id, Name: name, Version: newVersion,
		Description: description, UpdatedAt: time.Now().UTC(),
	}
	if process.Name == "" {
		process.Name = current.Name
	}
	s.Processes = append(s.Processes, process)

	for i := range s.Entries {
		if s.Entries[i].ProcessID == id && s.Entries[i].Status != domain.StatusArchived {
			s.Entries[i].NeedsReview = true
		}
	}
	s.Changelog = append(s.Changelog, ChangeRecord{
		ID: s.nextID("chg"), Type: "process_update", ProcessID: id,
		FromVersion: current.Version, ToVersion: newVersion,
		Reason: reason, At: process.UpdatedAt,
	})
	if err := s.persist(); err != nil {
		return nil, err
	}
	return &process, nil
}

// ReviewQueue returns every entry awaiting re-audit after a process change.
func (s *Store) ReviewQueue(processID string) []domain.TextEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.TextEntry
	for _, e := range s.Entries {
		if e.NeedsReview && (processID == "" || e.ProcessID == processID) {
			out = append(out, e)
		}
	}
	return out
}

// PortToVersion creates a draft copy of an existing entry on a newer
// process version so reviewers can re-audit and re-publish it. The old
// entry remains untouched, preserving published history.
func (s *Store) PortToVersion(entryID string, targetVersion int, editedBy string) (*domain.TextEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := s.entryIndexByID(entryID)
	if idx < 0 {
		return nil, ErrNotFound
	}
	src := s.Entries[idx]
	if err := s.validateProcessVersion(src.ProcessID, targetVersion); err != nil {
		return nil, err
	}
	if s.findEntryIndex(src.ErrorCode, src.ProcessID, targetVersion, src.Locale) >= 0 {
		return nil, ErrConflict
	}
	now := time.Now().UTC()
	entry := src
	entry.ID = s.nextID("ent")
	entry.ProcessVersion = targetVersion
	entry.Status = domain.StatusDraft
	entry.NeedsReview = true
	entry.ManualOverride = false
	entry.Revision = 1
	entry.CreatedAt = now
	entry.UpdatedAt = now
	recovery := append([]domain.RecoveryAction(nil), src.Recovery...)
	entry.Recovery = recovery
	entry.History = []domain.Revision{s.snapshot(&entry, "ported_from:"+src.ID, editedBy, false)}
	s.Entries = append(s.Entries, entry)
	if err := s.persist(); err != nil {
		return nil, err
	}
	return &entry, nil
}

// ClearReviewFlag marks an entry as reviewed without changing its content.
func (s *Store) ClearReviewFlag(entryID string) (*domain.TextEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.entryIndexByID(entryID)
	if idx < 0 {
		return nil, ErrNotFound
	}
	s.Entries[idx].NeedsReview = false
	if err := s.persist(); err != nil {
		return nil, err
	}
	entry := s.Entries[idx]
	return &entry, nil
}

// Resolve locates published copy for an error code on an explicit process
// version, walking the locale fallback chain. Fallback is restricted to the
// same process version: missing translations must never mix versions. If no
// locale in the chain has same-version published copy, ErrNoSameVersion is
// returned together with the chain for diagnostic display.
func (s *Store) Resolve(code, processID string, version int, locale string) (*domain.ResolveResult, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	chain := domain.LocaleChain(locale)
	for _, candidate := range chain {
		idx := s.findEntryIndex(code, processID, version, candidate)
		if idx < 0 {
			continue
		}
		entry := s.Entries[idx]
		if entry.Status != domain.StatusPublished {
			continue
		}
		return &domain.ResolveResult{
			Entry:           &entry,
			RequestedLocale: locale,
			ResolvedLocale:  candidate,
			FallbackUsed:    candidate != locale,
		}, chain, nil
	}
	return nil, chain, ErrNoSameVersion
}
