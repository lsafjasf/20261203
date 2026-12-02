// Package store 负责把领域数据持久化到 JSON 文件。
// 所有写操作在同一把互斥锁内完成“读-改-写-原子落盘”，
// 因此并发提交的预算校验与预留不会超卖。
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"prapproval/internal/domain"
)

const (
	FileBudgets      = "budgets.json"
	FileCatalog      = "catalog.json"
	FileApprovers    = "approvers.json"
	FileRequisitions = "requisitions.json"
	FileOpinions     = "opinions.json"
	FileReservations = "reservations.json"
	FileEvents       = "events.json"
	FileMeta         = "meta.json"
)

// Data 是全部 JSON 集合的内存视图。
type Data struct {
	BudgetVersions []domain.BudgetVersion
	Catalog        []domain.CatalogItem
	Roster         domain.RosterFile
	Requisitions   []*domain.Requisition
	Opinions       []domain.Opinion
	Reservations   []domain.Reservation
	Events         []domain.Event
	Seq            map[string]int
}

// Store 是 JSON 文件存储。
type Store struct {
	dir  string
	mu   sync.RWMutex
	data *Data
}

// Open 打开数据目录；若目录为空则写入本地种子数据。
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录 %s: %w", dir, err)
	}
	if _, err := os.Stat(filepath.Join(dir, FileBudgets)); errors.Is(err, os.ErrNotExist) {
		if err := WriteSeed(dir, DefaultSeed()); err != nil {
			return nil, err
		}
	}
	s := &Store{dir: dir, data: &Data{Seq: map[string]int{}}}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	d := &Data{Seq: map[string]int{}}
	var budgets struct {
		BudgetVersions []domain.BudgetVersion `json:"budget_versions"`
	}
	if err := readJSON(filepath.Join(s.dir, FileBudgets), &budgets); err != nil {
		return err
	}
	d.BudgetVersions = budgets.BudgetVersions

	var catalog struct {
		Items []domain.CatalogItem `json:"items"`
	}
	if err := readJSON(filepath.Join(s.dir, FileCatalog), &catalog); err != nil {
		return err
	}
	d.Catalog = catalog.Items

	if err := readJSON(filepath.Join(s.dir, FileApprovers), &d.Roster); err != nil {
		return err
	}
	if d.Roster.Assignments == nil {
		d.Roster.Assignments = map[string]string{}
	}
	var reqs struct {
		Requisitions []*domain.Requisition `json:"requisitions"`
	}
	if err := readJSON(filepath.Join(s.dir, FileRequisitions), &reqs); err != nil {
		return err
	}
	d.Requisitions = reqs.Requisitions

	var opinions struct {
		Opinions []domain.Opinion `json:"opinions"`
	}
	if err := readJSON(filepath.Join(s.dir, FileOpinions), &opinions); err != nil {
		return err
	}
	d.Opinions = opinions.Opinions

	var reservations struct {
		Reservations []domain.Reservation `json:"reservations"`
	}
	if err := readJSON(filepath.Join(s.dir, FileReservations), &reservations); err != nil {
		return err
	}
	d.Reservations = reservations.Reservations

	var events struct {
		Events []domain.Event `json:"events"`
	}
	if err := readJSON(filepath.Join(s.dir, FileEvents), &events); err != nil {
		return err
	}
	d.Events = events.Events

	var meta struct {
		Seq map[string]int `json:"seq"`
	}
	if err := readJSON(filepath.Join(s.dir, FileMeta), &meta); err != nil {
		return err
	}
	d.Seq = meta.Seq
	if d.Seq == nil {
		d.Seq = map[string]int{}
	}
	s.data = d
	return nil
}

// Update 在写锁内执行用例；fn 返回错误则不落盘。
func (s *Store) Update(fn func(d *Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.data); err != nil {
		return err
	}
	return s.persistLocked()
}

// View 在读锁内读取数据。
func (s *Store) View(fn func(d *Data) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return fn(s.data)
}

// Dir 返回数据目录。
func (s *Store) Dir() string { return s.dir }

// NextID 生成带日期与递增序号的可读 ID，必须在 Update 内调用。
func (d *Data) NextID(prefix string, now time.Time) string {
	d.Seq[prefix]++
	return fmt.Sprintf("%s-%s-%04d", prefix, now.Format("20060102"), d.Seq[prefix])
}

func (s *Store) persistLocked() error {
	d := s.data
	writes := []struct {
		name    string
		payload any
	}{
		{FileBudgets, map[string]any{"budget_versions": d.BudgetVersions}},
		{FileCatalog, map[string]any{"items": d.Catalog}},
		{FileApprovers, d.Roster},
		{FileRequisitions, map[string]any{"requisitions": d.Requisitions}},
		{FileOpinions, map[string]any{"opinions": d.Opinions}},
		{FileReservations, map[string]any{"reservations": d.Reservations}},
		{FileEvents, map[string]any{"events": d.Events}},
		{FileMeta, map[string]any{"seq": d.Seq}},
	}
	for _, w := range writes {
		if err := writeJSONAtomic(filepath.Join(s.dir, w.name), w.payload); err != nil {
			return fmt.Errorf("写入 %s: %w", w.name, err)
		}
	}
	return nil
}

func readJSON(path string, dst any) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("解析 %s: %w", path, err)
	}
	return nil
}

func writeJSONAtomic(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// WriteSeed 把种子数据写入目录（供 cmd/seeddata 与 Open 自动播种使用）。
func WriteSeed(dir string, d *Data) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	files := map[string]any{
		FileBudgets:      map[string]any{"budget_versions": d.BudgetVersions},
		FileCatalog:      map[string]any{"items": d.Catalog},
		FileApprovers:    d.Roster,
		FileRequisitions: map[string]any{"requisitions": []*domain.Requisition{}},
		FileOpinions:     map[string]any{"opinions": []domain.Opinion{}},
		FileReservations: map[string]any{"reservations": []domain.Reservation{}},
		FileEvents:       map[string]any{"events": d.Events},
		FileMeta:         map[string]any{"seq": map[string]int{}},
	}
	for name, payload := range files {
		if err := writeJSONAtomic(filepath.Join(dir, name), payload); err != nil {
			return err
		}
	}
	return nil
}
