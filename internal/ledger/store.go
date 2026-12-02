package ledger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// 数据文件名称。用途说明、许可证快照、历史风险按需求分别写入独立 JSON 文件。
const (
	fileApps         = "apps.json"
	fileDependencies = "dependencies.json"
	fileMappings     = "mappings.json"
	fileSnapshots    = "license_snapshots.json"
	fileNotes        = "usage_notes.json"
	fileRisks        = "historical_risks.json"
	fileEvents       = "events.json"
	fileReports      = "app_reports.json"
)

// Store 是基于本地 JSON 文件的持久化层，带互斥锁与原子替换写入。
type Store struct {
	mu  sync.RWMutex
	dir string

	Apps      map[string]*App             `json:"-"`
	Deps      map[string]*Dependency      `json:"-"` // 按依赖名称
	Mappings  []Mapping                   `json:"-"`
	Snapshots map[string]*LicenseSnapshot `json:"-"` // 按 DepName 保存最新快照
	Notes     map[string]*UsageNote       `json:"-"` // 按 note key
	Risks     []HistoricalRisk            `json:"-"`
	Events    []UpgradeEvent              `json:"-"`
	Reports   map[string]*AppReport       `json:"-"`
}

// NewStore 打开（或初始化）数据目录并载入全部 JSON 文件。
func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir %q: %w", dir, err)
	}
	s := &Store{
		dir:       dir,
		Apps:      map[string]*App{},
		Deps:      map[string]*Dependency{},
		Snapshots: map[string]*LicenseSnapshot{},
		Notes:     map[string]*UsageNote{},
		Reports:   map[string]*AppReport{},
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) path(name string) string { return filepath.Join(s.dir, name) }

// load 读取所有集合文件；文件不存在时视为空集合（首次启动）。
func (s *Store) load() error {
	if err := loadJSON(s.path(fileApps), &s.Apps); err != nil {
		return err
	}
	if err := loadJSON(s.path(fileDependencies), &s.Deps); err != nil {
		return err
	}
	if err := loadJSON(s.path(fileMappings), &s.Mappings); err != nil {
		return err
	}
	if err := loadJSON(s.path(fileSnapshots), &s.Snapshots); err != nil {
		return err
	}
	if err := loadJSON(s.path(fileNotes), &s.Notes); err != nil {
		return err
	}
	if err := loadJSON(s.path(fileRisks), &s.Risks); err != nil {
		return err
	}
	if err := loadJSON(s.path(fileEvents), &s.Events); err != nil {
		return err
	}
	if err := loadJSON(s.path(fileReports), &s.Reports); err != nil {
		return err
	}
	return nil
}

func loadJSON(path string, dst any) error {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if len(bytesTrimSpace(b)) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, dst); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

func bytesTrimSpace(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\n' || b[0] == '\r' || b[0] == '\t') {
		b = b[1:]
	}
	return b
}

// saveJSON 以“临时文件 + rename”方式原子写入 JSON，避免写一半损坏数据。
func saveJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp for %s: %w", path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	_ = os.Chmod(tmpName, 0o644)
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp %s: %w", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

// Persist* 系列方法在调用方已持有（或不需要）锁时持久化对应集合。
func (s *Store) persistApps() error      { return saveJSON(s.path(fileApps), s.Apps) }
func (s *Store) persistDeps() error      { return saveJSON(s.path(fileDependencies), s.Deps) }
func (s *Store) persistMappings() error  { return saveJSON(s.path(fileMappings), s.Mappings) }
func (s *Store) persistSnapshots() error { return saveJSON(s.path(fileSnapshots), s.Snapshots) }
func (s *Store) persistNotes() error     { return saveJSON(s.path(fileNotes), s.Notes) }
func (s *Store) persistRisks() error     { return saveJSON(s.path(fileRisks), s.Risks) }
func (s *Store) persistEvents() error    { return saveJSON(s.path(fileEvents), s.Events) }
func (s *Store) persistReports() error   { return saveJSON(s.path(fileReports), s.Reports) }

// SnapshotFiles 返回数据目录中预期的 JSON 文件清单（供自检/文档使用）。
func (s *Store) SnapshotFiles() []string {
	return []string{fileApps, fileDependencies, fileMappings, fileSnapshots, fileNotes, fileRisks, fileEvents, fileReports}
}

// SortedMappings 返回按 AppID、DepName 排序的映射，保证输出稳定。
func SortedMappings(ms []Mapping) []Mapping {
	out := append([]Mapping(nil), ms...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].AppID != out[j].AppID {
			return out[i].AppID < out[j].AppID
		}
		return out[i].DepName < out[j].DepName
	})
	return out
}
