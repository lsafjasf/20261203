// Package store 用本地 JSON 文件维护行程方案、已确认订单和过期项。
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"tripapp/internal/domain"
)

const (
	plansFile   = "plans.json"
	ordersFile  = "orders.json"
	expiredFile = "expired.json"
)

// Store 负责 data 目录下三个 JSON 文件的读写。
type Store struct {
	dir string
}

// New 创建持久化存储，目录不存在时自动创建。
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return &Store{dir: dir}, nil
}

// LoadPlans 读取全部方案，文件不存在时返回空映射。
func (s *Store) LoadPlans() (map[string]*domain.Plan, error) {
	var plans map[string]*domain.Plan
	if err := readJSON(filepath.Join(s.dir, plansFile), &plans); err != nil {
		return nil, err
	}
	if plans == nil {
		plans = map[string]*domain.Plan{}
	}
	return plans, nil
}

// SavePlans 原子写入方案文件。
func (s *Store) SavePlans(plans map[string]*domain.Plan) error {
	return writeJSON(filepath.Join(s.dir, plansFile), plans)
}

// LoadOrders 读取全部订单（含已取消/已过期但保留的订单）。
func (s *Store) LoadOrders() (map[string]*domain.Order, error) {
	var orders map[string]*domain.Order
	if err := readJSON(filepath.Join(s.dir, ordersFile), &orders); err != nil {
		return nil, err
	}
	if orders == nil {
		orders = map[string]*domain.Order{}
	}
	return orders, nil
}

// SaveOrders 原子写入订单文件。
func (s *Store) SaveOrders(orders map[string]*domain.Order) error {
	return writeJSON(filepath.Join(s.dir, ordersFile), orders)
}

// LoadExpired 读取过期项留痕。
func (s *Store) LoadExpired() ([]domain.ExpiredEntry, error) {
	var entries []domain.ExpiredEntry
	if err := readJSON(filepath.Join(s.dir, expiredFile), &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// SaveExpired 原子写入过期项文件。
func (s *Store) SaveExpired(entries []domain.ExpiredEntry) error {
	return writeJSON(filepath.Join(s.dir, expiredFile), entries)
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

// writeJSON 先写临时文件再 rename，避免半成品 JSON。
func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", path, err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp for %s: %w", path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename into %s: %w", path, err)
	}
	return nil
}
