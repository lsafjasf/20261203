// Package store 用 JSON 文件维护资料池、项目、推荐清单、
// 忽略理由、固定项、依据快照与增量重算记录。
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"readinglist/internal/domain"
)

var ErrNotFound = errors.New("record not found")

// DB 是 data/db.json 的内存镜像，所有写操作通过同一把锁串行化。
type DB struct {
	mu  sync.RWMutex
	dir string
	domain.State
}

// Open 读取数据目录中的 db.json，文件不存在时返回空库。
func Open(dir string) (*DB, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	db := &DB{dir: dir}
	path := filepath.Join(dir, "db.json")
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return db, nil
	case err != nil:
		return nil, fmt.Errorf("read db: %w", err)
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &db.State); err != nil {
			return nil, fmt.Errorf("parse db: %w", err)
		}
	}
	return db, nil
}

// Save 原子写回：先写临时文件再 rename，避免半截 JSON 破坏清单状态。
func (db *DB) Save() error {
	db.mu.Lock()
	defer db.mu.Unlock()

	raw, err := json.MarshalIndent(db.State, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal db: %w", err)
	}
	path := filepath.Join(db.dir, "db.json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("write tmp db: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("rename db: %w", err)
	}
	return nil
}

// Snapshot 返回当前状态的深拷贝，避免调用方绕过锁修改内部数据。
func (db *DB) Snapshot() domain.State {
	db.mu.RLock()
	defer db.mu.RUnlock()

	raw, _ := json.Marshal(db.State)
	var out domain.State
	_ = json.Unmarshal(raw, &out)
	return out
}

// Dir 返回 JSON 文件所在目录，供测试重开同一数据目录。
func (db *DB) Dir() string {
	return db.dir
}

// Mutate 在写锁内执行修改函数，返回错误时调用方决定是否落盘。
func (db *DB) Mutate(mutate func(*domain.State) error) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	return mutate(&db.State)
}
