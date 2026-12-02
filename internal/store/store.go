package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"defectreview/internal/model"
)

type Data struct {
	Reports     []*model.Report    `json:"reports"`
	Emails      []model.Email      `json:"emails"`
	Versions    []model.Version    `json:"versions"`
	Evidence    []model.Evidence   `json:"evidence"`
	Withdrawals []model.Withdrawal `json:"withdrawals"`
}

type fileEnvelope[T any] struct {
	Schema int `json:"schema"`
	Data   []T `json:"data"`
}

type Store struct {
	dir string
}

func New(dir string) *Store { return &Store{dir: dir} }

func (s *Store) Dir() string { return s.dir }

func (s *Store) Exists() bool {
	_, err := os.Stat(filepath.Join(s.dir, "reports.json"))
	return err == nil
}

func (s *Store) Ensure() error {
	for _, name := range []string{"attachments", "exports"} {
		if err := os.MkdirAll(filepath.Join(s.dir, name), 0o755); err != nil {
			return fmt.Errorf("create %s: %w", name, err)
		}
	}
	return nil
}

func (s *Store) Load() (*Data, error) {
	data := &Data{}
	var reportDoc fileEnvelope[*model.Report]
	if err := s.read("reports.json", &reportDoc); err != nil {
		return nil, err
	}
	data.Reports = reportDoc.Data
	var emailDoc fileEnvelope[model.Email]
	if err := s.read("emails.json", &emailDoc); err != nil {
		return nil, err
	}
	data.Emails = emailDoc.Data
	var versionDoc fileEnvelope[model.Version]
	if err := s.read("versions.json", &versionDoc); err != nil {
		return nil, err
	}
	data.Versions = versionDoc.Data
	var evidenceDoc fileEnvelope[model.Evidence]
	if err := s.read("evidence.json", &evidenceDoc); err != nil {
		return nil, err
	}
	data.Evidence = evidenceDoc.Data
	var withdrawalDoc fileEnvelope[model.Withdrawal]
	if err := s.read("withdrawals.json", &withdrawalDoc); err != nil {
		return nil, err
	}
	data.Withdrawals = withdrawalDoc.Data
	if data.Reports == nil {
		data.Reports = []*model.Report{}
	}
	return data, nil
}

func (s *Store) read(name string, target any) error {
	path := filepath.Join(s.dir, name)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}
	return nil
}

func (s *Store) SaveReports(reports []*model.Report) error {
	return s.write("reports.json", reports)
}

func (s *Store) SaveEmails(emails []model.Email) error {
	return s.write("emails.json", emails)
}

func (s *Store) SaveVersions(versions []model.Version) error {
	return s.write("versions.json", versions)
}

func (s *Store) SaveEvidence(evidence []model.Evidence) error {
	return s.write("evidence.json", evidence)
}

func (s *Store) SaveWithdrawals(withdrawals []model.Withdrawal) error {
	return s.write("withdrawals.json", withdrawals)
}

func (s *Store) write(name string, data any) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	payload, err := encodeEnvelope(data)
	if err != nil {
		return fmt.Errorf("encode %s: %w", name, err)
	}
	path := filepath.Join(s.dir, name)
	temp, err := os.CreateTemp(s.dir, "."+name+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp %s: %w", name, err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(payload); err != nil {
		temp.Close()
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("sync %s: %w", name, err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", name, err)
	}
	if err := os.Chmod(tempName, 0o644); err != nil {
		return fmt.Errorf("chmod %s: %w", name, err)
	}
	if err := os.Rename(tempName, path); err != nil {
		return fmt.Errorf("rename %s: %w", name, err)
	}
	return nil
}

func encodeEnvelope(data any) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("{\n  \"schema\": 1,\n  \"data\": ")
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("  ", "  ")
	if err := enc.Encode(data); err != nil {
		return nil, err
	}
	buf.WriteString("}\n")
	return buf.Bytes(), nil
}

func (s *Store) AttachmentPath(name string) string {
	return filepath.Join(s.dir, "attachments", name)
}
