package service

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"defectreview/internal/model"
)

type EvidenceInput struct {
	Name        string `json:"name"`
	Note        string `json:"note"`
	ContentType string `json:"contentType"`
	URL         string `json:"url"`
	Data        string `json:"data,omitempty"`
	AddedBy     string `json:"addedBy"`
}

func (s *Service) AddEvidence(reportID string, input EvidenceInput) (*model.Evidence, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	report := s.findReportLocked(reportID)
	if report == nil {
		return nil, model.ErrNotFound
	}
	name := safeAttachmentName(input.Name)
	if strings.TrimSpace(input.Name) == "" {
		name = "attachment.bin"
	}
	if input.AddedBy == "" {
		input.AddedBy = "reviewer"
	}
	evidence := model.Evidence{
		ID:          newID("evd"),
		ReportID:    reportID,
		Name:        name,
		Note:        strings.TrimSpace(input.Note),
		ContentType: strings.TrimSpace(input.ContentType),
		URL:         strings.TrimSpace(input.URL),
		AddedBy:     input.AddedBy,
		CreatedAt:   s.now(),
	}
	if evidence.URL != "" {
		parsed, err := url.Parse(evidence.URL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return nil, fmt.Errorf("%w: evidence url must be an http(s) URL", model.ErrInvalid)
		}
	}
	if raw := strings.TrimSpace(input.Data); raw != "" {
		if comma := strings.Index(raw, ","); strings.HasPrefix(raw, "data:") && comma >= 0 {
			raw = raw[comma+1:]
		}
		payload, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid base64 attachment", model.ErrInvalid)
		}
		if len(payload) > 10*1024*1024 {
			return nil, fmt.Errorf("%w: attachment exceeds 10 MB", model.ErrInvalid)
		}
		sum := sha256.Sum256(payload)
		storedName := evidence.ID + "-" + name
		path := s.store.AttachmentPath(storedName)
		if err := os.WriteFile(path, payload, 0o644); err != nil {
			return nil, fmt.Errorf("write attachment: %w", err)
		}
		evidence.Size = int64(len(payload))
		evidence.SHA256 = hex.EncodeToString(sum[:])
		evidence.StoredPath = filepath.ToSlash(filepath.Join("attachments", storedName))
	}
	if evidence.Size == 0 && evidence.StoredPath == "" && evidence.URL == "" && evidence.Note == "" {
		return nil, fmt.Errorf("%w: evidence needs file data, url or note", model.ErrInvalid)
	}
	s.data.Evidence = append(s.data.Evidence, evidence)
	report.EvidenceIDs = append(report.EvidenceIDs, evidence.ID)
	if err := s.commitLocked(report, "evidence_added", input.AddedBy); err != nil {
		return nil, err
	}
	return &evidence, nil
}

func (s *Service) EvidenceFile(id string) (*model.Evidence, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, item := range s.data.Evidence {
		if item.ID != id {
			continue
		}
		if item.StoredPath == "" {
			return nil, "", fmt.Errorf("%w: evidence has no stored file", model.ErrNotFound)
		}
		path := filepath.Join(s.store.Dir(), filepath.FromSlash(item.StoredPath))
		return &item, path, nil
	}
	return nil, "", model.ErrNotFound
}

func safeAttachmentName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	name = strings.Trim(name, ".")
	if name == "" {
		return "attachment.bin"
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.', r == '-', r == '_':
			b.WriteRune(r)
		case r > 127:
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if utf8.RuneCountInString(out) > 100 {
		runes := []rune(out)
		out = string(runes[:100])
	}
	if out == "" || out == "." || out == ".." {
		return "attachment.bin"
	}
	return out
}
