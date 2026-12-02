package store

import (
	"time"

	"redactd/internal/redact"
)

// SaveMappings stores token -> original mappings produced by tokenization.
func (s *Store) SaveMappings(callID string, mappings []redact.Mapping) error {
	if len(mappings) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var rf recoveryFile
	if err := s.readJSON("recovery.json", &rf); err != nil {
		return err
	}
	if rf.Mappings == nil {
		rf.Mappings = map[string]recoveryEntry{}
	}
	for _, m := range mappings {
		rf.Mappings[m.Token] = recoveryEntry{
			CallID:    callID,
			Path:      m.Path,
			Original:  m.Original,
			CreatedAt: time.Now().UTC(),
		}
	}
	return s.writeJSON("recovery.json", rf)
}

// Recover looks up a token for an auditor and always appends an access-log
// entry with the stated reason.
func (s *Store) Recover(auditor, token, reason string) (original string, found bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rf recoveryFile
	if err := s.readJSON("recovery.json", &rf); err != nil {
		return "", false, err
	}
	entry, ok := rf.Mappings[token]
	rf.AccessLog = append(rf.AccessLog, AccessLogEntry{
		Time:    time.Now().UTC(),
		Auditor: auditor,
		Token:   token,
		Reason:  reason,
		Found:   ok,
	})
	if werr := s.writeJSON("recovery.json", rf); werr != nil {
		return "", false, werr
	}
	if !ok {
		return "", false, nil
	}
	return entry.Original, true, nil
}

// AccessLog returns the auditor access log, newest first.
func (s *Store) AccessLog() ([]AccessLogEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rf recoveryFile
	if err := s.readJSON("recovery.json", &rf); err != nil {
		return nil, err
	}
	log := rf.AccessLog
	for i, j := 0, len(log)-1; i < j; i, j = i+1, j-1 {
		log[i], log[j] = log[j], log[i]
	}
	return log, nil
}
