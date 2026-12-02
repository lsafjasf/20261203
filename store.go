package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Store struct {
	mu      sync.Mutex
	dataDir string
	state   State
}

func NewStore(dataDir string) (*Store, error) {
	s := &Store{dataDir: dataDir}
	if err := os.MkdirAll(filepath.Join(dataDir, "snapshots"), 0o755); err != nil {
		return nil, err
	}
	if err := s.load(); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		s.state = seedState()
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) load() error {
	b, err := os.ReadFile(filepath.Join(s.dataDir, "state.json"))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, &s.state)
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dataDir, "state.json.tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dataDir, "state.json"))
}

// saveSnapshotLocked writes a comparison snapshot to its own JSON file.
func (s *Store) saveSnapshotLocked(snap Snapshot) (string, error) {
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("snapshot-%s.json", snap.ID)
	path := filepath.Join(s.dataDir, "snapshots", name)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return "", err
	}
	return name, nil
}

func nowISO() string { return time.Now().Format(time.RFC3339) }

func newID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano()/int64(time.Millisecond))
}

func seedState() State {
	return State{
		BaseCurrency:  "CNY",
		RequiredQuals: []string{"ISO9001", "纳税信用A级"},
		Metrics: []MetricDef{
			{ID: "price", Name: "年化成本", Version: "v2", Direction: "low", Weight: 0.4},
			{ID: "delivery", Name: "交付周期(天)", Version: "v2", Direction: "low", Weight: 0.2},
			{ID: "defect", Name: "不良率(%)", Version: "v2", Direction: "low", Weight: 0.2},
			{ID: "service", Name: "服务评分", Version: "v2", Direction: "high", Weight: 0.2},
		},
		Suppliers: []Supplier{
			{
				ID:             "S1",
				Name:           "华翔精密",
				Quote:          Quote{Amount: 120000, Currency: "CNY", TaxPeriod: "month"},
				Qualifications: []string{"ISO9001", "纳税信用A级"},
				Metrics: []MetricValue{
					{MetricID: "delivery", Version: "v2", Value: 15},
					{MetricID: "defect", Version: "v2", Value: 0.8},
					{MetricID: "service", Version: "v2", Value: 88},
				},
			},
			{
				ID:             "S2",
				Name:           "Nordic Parts AB",
				Quote:          Quote{Amount: 14500, Currency: "EUR", TaxPeriod: "month"},
				Qualifications: []string{"ISO9001", "纳税信用A级"},
				Metrics: []MetricValue{
					{MetricID: "delivery", Version: "v2", Value: 30},
					{MetricID: "defect", Version: "v2", Value: 0.4},
					{MetricID: "service", Version: "v1", Value: 95}, // old version -> not comparable
				},
			},
			{
				ID:             "S3",
				Name:           "Delta Components",
				Quote:          Quote{Amount: 51000, Currency: "USD", TaxPeriod: "quarter"},
				Qualifications: []string{"ISO9001"},
				Metrics: []MetricValue{
					{MetricID: "delivery", Version: "v2", Value: 22},
					// defect missing entirely -> not comparable
					{MetricID: "service", Version: "v2", Value: 76},
				},
			},
			{
				ID:             "S4",
				Name:           "恒力电子",
				Quote:          Quote{Amount: 1380000, Currency: "CNY", TaxPeriod: "year"},
				Qualifications: []string{"ISO9001", "纳税信用A级"},
				Metrics: []MetricValue{
					{MetricID: "delivery", Version: "v2", Value: 18},
					{MetricID: "defect", Version: "v2", Value: 1.1},
					{MetricID: "service", Version: "v2", Value: 82},
				},
			},
		},
		FxRates:        map[string]float64{"CNY": 1, "USD": 7.1, "EUR": 7.8},
		Rankings:       []Ranking{},
		Conclusions:    map[string]Conclusion{},
		TieResolutions: map[string]TieResolution{},
	}
}
