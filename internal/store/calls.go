package store

import (
	"encoding/json"
	"time"

	"redactd/internal/redact"
)

// CallRecord is one node of the call chain shown on the web page.
type CallRecord struct {
	CallID   string          `json:"call_id"`
	AuditID  string          `json:"audit_id"`
	Time     time.Time       `json:"time"`
	Tool     string          `json:"tool"`
	ToolName string          `json:"tool_name"`
	Caller   string          `json:"caller"`
	Model    string          `json:"model"`
	Purpose  string          `json:"purpose"`
	Status   string          `json:"status"` // "redacted" or "terminated"
	Hits     []redact.Hit    `json:"hits"`
	Redacted json.RawMessage `json:"redacted,omitempty"`
	Error    string          `json:"error,omitempty"`
}

// AppendCall persists a call record.
func (s *Store) AppendCall(rec CallRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var records []CallRecord
	if err := s.readJSON("calls.json", &records); err != nil {
		return err
	}
	records = append(records, rec)
	return s.writeJSON("calls.json", records)
}

// Calls returns all call records, newest first.
func (s *Store) Calls() ([]CallRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var records []CallRecord
	if err := s.readJSON("calls.json", &records); err != nil {
		return nil, err
	}
	for i, j := 0, len(records)-1; i < j; i, j = i+1, j-1 {
		records[i], records[j] = records[j], records[i]
	}
	return records, nil
}
