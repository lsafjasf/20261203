package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed data
var dataFS embed.FS

var (
	ErrRuleNotFound      = errors.New("rule not found")
	ErrProtectedRule     = errors.New("platform or non-disableable baseline rule is protected")
	ErrInvalidRuleChange = errors.New("invalid rule change")
	ErrRuleAlreadyExists = errors.New("rule id already exists")
	ErrUnsupportedLayer  = errors.New("only tenant and workflow rules can be changed through admin API")
)

var ruleFilePaths = map[Layer]string{
	LayerPlatform:      "rules/platform_baseline.json",
	LayerContentSafety: "rules/content_safety.json",
	LayerSystemPrompt:  "rules/system_prompt.json",
	LayerWorkflow:      "rules/workflow_permissions.json",
	LayerTenant:        "rules/tenant_rules.json",
}

type Store struct {
	dir       string
	mu        sync.Mutex
	now       func() time.Time
	ruleFiles map[Layer]*RuleFile
	versions  VersionLog
	audit     AuditLog
	samples   SampleFile
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "rules"), 0o755); err != nil {
		return nil, err
	}
	store := &Store{
		dir:       dir,
		now:       time.Now,
		ruleFiles: make(map[Layer]*RuleFile),
	}
	if err := store.ensureEmbeddedSeed(); err != nil {
		return nil, err
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) ensureEmbeddedSeed() error {
	return fs.WalkDir(dataFS, "data", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		relative := strings.TrimPrefix(path, "data/")
		target := filepath.Join(s.dir, filepath.FromSlash(relative))
		if _, statErr := os.Stat(target); statErr == nil {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		contents, readErr := dataFS.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		return os.WriteFile(target, contents, 0o644)
	})
}

func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ruleFiles = make(map[Layer]*RuleFile)
	for layer, relativePath := range ruleFilePaths {
		var file RuleFile
		if err := readJSONFile(filepath.Join(s.dir, relativePath), &file); err != nil {
			return err
		}
		file.Layer = layer
		s.ruleFiles[layer] = &file
	}
	if err := readJSONFile(filepath.Join(s.dir, "rule_versions.json"), &s.versions); err != nil {
		return err
	}
	if s.versions.Records == nil {
		s.versions.Records = []VersionRecord{}
	}
	if err := readJSONFile(filepath.Join(s.dir, "audit_events.json"), &s.audit); err != nil {
		return err
	}
	if s.audit.Events == nil {
		s.audit.Events = []AuditEvent{}
	}
	if err := readJSONFile(filepath.Join(s.dir, "conflict_samples.json"), &s.samples); err != nil {
		return err
	}
	if s.samples.Samples == nil {
		s.samples.Samples = []ConflictSample{}
	}
	return nil
}

func (s *Store) Rules() []Rule {
	s.mu.Lock()
	defer s.mu.Unlock()
	rules := make([]Rule, 0, 32)
	for _, info := range LayerOrder {
		if file := s.ruleFiles[info.Key]; file != nil {
			rules = append(rules, file.Rules...)
		}
	}
	return rules
}

func (s *Store) RuleByID(id string) (Rule, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, file := range s.ruleFiles {
		for _, rule := range file.Rules {
			if rule.ID == id {
				return rule, true
			}
		}
	}
	return Rule{}, false
}

func (s *Store) Samples() []ConflictSample {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]ConflictSample(nil), s.samples.Samples...)
}

func (s *Store) SampleByID(id string) (ConflictSample, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sample := range s.samples.Samples {
		if sample.ID == id {
			return sample, true
		}
	}
	return ConflictSample{}, false
}

func (s *Store) VersionRecords() []VersionRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]VersionRecord(nil), s.versions.Records...)
}

func (s *Store) AuditEvents() []AuditEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]AuditEvent(nil), s.audit.Events...)
}

func readJSONFile(path string, target any) error {
	contents, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(contents, target)
}

func writeJSONAtomic(path string, value any) error {
	contents, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	contents = append(contents, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".rule-console-*.tmp")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(contents); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Chmod(0o644); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}
