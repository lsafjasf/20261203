package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

type Store struct {
	dir string
	mu  sync.Mutex

	Course        Course           `json:"course"`
	Objectives    []Objective      `json:"objectives"`
	Modules       []Module         `json:"modules"`
	Chapters      []Chapter        `json:"chapters"`
	HourSnapshots []HourSnapshot   `json:"hourSnapshots"`
	LegacyPaths   []LegacyPath     `json:"legacyPaths"`
	Versions      []CourseVersion  `json:"versions"`
	AuditEvents   []AuditEvent     `json:"auditEvents"`
	LastReport    *RecomputeReport `json:"lastReport,omitempty"`
}

func NewStore(dir string) *Store {
	return &Store{
		dir:           dir,
		Objectives:    []Objective{},
		Modules:       []Module{},
		Chapters:      []Chapter{},
		HourSnapshots: []HourSnapshot{},
		LegacyPaths:   []LegacyPath{},
		Versions:      []CourseVersion{},
		AuditEvents:   []AuditEvent{},
	}
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.loadFile("course.json", &s.Course); err != nil {
		return err
	}
	if err := s.loadFile("objectives.json", &s.Objectives); err != nil {
		return err
	}
	if err := s.loadFile("required_modules.json", &s.Modules); err != nil {
		return err
	}
	if err := s.loadFile("chapters.json", &s.Chapters); err != nil {
		return err
	}
	if err := s.loadFile("hour_snapshots.json", &s.HourSnapshots); err != nil {
		return err
	}
	if err := s.loadFile("legacy_paths.json", &s.LegacyPaths); err != nil {
		return err
	}
	if err := s.loadFile("versions.json", &s.Versions); err != nil {
		return err
	}
	if err := s.loadFile("audit_log.json", &s.AuditEvents); err != nil {
		return err
	}
	if err := s.loadFile("recompute_report.json", &s.LastReport); err != nil {
		return err
	}
	s.normalize()
	return nil
}

func normalizeStringSlice(value *[]string) {
	if *value == nil {
		*value = []string{}
	}
}

func normalizeChapter(chapter *Chapter) {
	normalizeStringSlice(&chapter.ObjectiveIDs)
	normalizeStringSlice(&chapter.ModuleIDs)
	normalizeStringSlice(&chapter.PrerequisiteIDs)
	if chapter.ExerciseSuggestions == nil {
		chapter.ExerciseSuggestions = []ExerciseSuggestion{}
	}
}

func (s *Store) normalize() {
	normalizeStringSlice(&s.Course.TargetObjectiveIDs)
	if s.Objectives == nil {
		s.Objectives = []Objective{}
	}
	if s.Modules == nil {
		s.Modules = []Module{}
	}
	if s.Chapters == nil {
		s.Chapters = []Chapter{}
	}
	for i := range s.Chapters {
		normalizeChapter(&s.Chapters[i])
	}
	if s.HourSnapshots == nil {
		s.HourSnapshots = []HourSnapshot{}
	}
	if s.LegacyPaths == nil {
		s.LegacyPaths = []LegacyPath{}
	}
	if s.Versions == nil {
		s.Versions = []CourseVersion{}
	}
	for i := range s.Versions {
		snapshot := &s.Versions[i].Snapshot
		normalizeStringSlice(&snapshot.Course.TargetObjectiveIDs)
		if snapshot.Objectives == nil {
			snapshot.Objectives = []Objective{}
		}
		if snapshot.Modules == nil {
			snapshot.Modules = []Module{}
		}
		if snapshot.Chapters == nil {
			snapshot.Chapters = []Chapter{}
		}
		for j := range snapshot.Chapters {
			normalizeChapter(&snapshot.Chapters[j])
		}
	}
	if s.AuditEvents == nil {
		s.AuditEvents = []AuditEvent{}
	}
	if s.LastReport != nil {
		normalizeStringSlice(&s.LastReport.ChangedObjectiveIDs)
		normalizeStringSlice(&s.LastReport.AffectedChapterIDs)
		normalizeStringSlice(&s.LastReport.RecomputedIDs)
		normalizeStringSlice(&s.LastReport.SkippedProtectedIDs)
	}
}

func (s *Store) loadFile(name string, value any) error {
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, value)
}

func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}

	files := []struct {
		name  string
		value any
	}{
		{"course.json", s.Course},
		{"objectives.json", s.Objectives},
		{"required_modules.json", s.Modules},
		{"chapters.json", s.Chapters},
		{"hour_snapshots.json", s.HourSnapshots},
		{"legacy_paths.json", s.LegacyPaths},
		{"versions.json", s.Versions},
		{"audit_log.json", s.AuditEvents},
		{"recompute_report.json", s.LastReport},
	}
	for _, file := range files {
		if err := s.saveFile(file.name, file.value); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) saveFile(name string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := filepath.Join(s.dir, name+".tmp")
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpPath, filepath.Join(s.dir, name))
}

func (s *Store) JSONPath(name string) (string, bool) {
	allowed := map[string]string{
		"course":           "course.json",
		"objectives":       "objectives.json",
		"required-modules": "required_modules.json",
		"chapters":         "chapters.json",
		"hour-snapshots":   "hour_snapshots.json",
		"legacy-paths":     "legacy_paths.json",
		"versions":         "versions.json",
		"audit-log":        "audit_log.json",
		"recompute-report": "recompute_report.json",
	}
	filename, ok := allowed[name]
	if !ok {
		return "", false
	}
	return filepath.Join(s.dir, filename), true
}
