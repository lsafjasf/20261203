package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Task lifecycle statuses.
const (
	StatusQueued   = "queued"   // 排队中
	StatusRunning  = "running"  // 处理中
	StatusPartial  = "partial"  // 部分完成
	StatusFailed   = "failed"   // 失败
	StatusSucceeded = "succeeded" // 全部完成
	StatusCanceled = "canceled" // 已取消（仅停止未执行分片）
)

// Shard lifecycle statuses.
const (
	ShardPending  = "pending"
	ShardLeased   = "leased"
	ShardDone     = "done"
	ShardFailed   = "failed"
	ShardCanceled = "canceled"
)

type Shard struct {
	Index      int        `json:"index"`
	Status     string     `json:"status"`
	Attempts   int        `json:"attempts"`
	LeaseOwner string     `json:"lease_owner,omitempty"`
	LeaseUntil *time.Time `json:"lease_until,omitempty"`
	Tokens     int        `json:"tokens,omitempty"`
	CostMilli  int64      `json:"cost_milli,omitempty"` // 千分之一元
	FailReason string     `json:"fail_reason,omitempty"`
	FailAdvice string     `json:"fail_advice,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

type Task struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	TotalShards    int        `json:"total_shards"`
	FailRate       int        `json:"fail_rate"` // mock 失败率 0-100
	Status         string     `json:"status"`
	CancelRequested bool      `json:"cancel_requested,omitempty"`
	DoneShards     int        `json:"done_shards"`
	FailedShards   int        `json:"failed_shards"`
	CanceledShards int        `json:"canceled_shards"`
	TotalTokens    int        `json:"total_tokens"`
	TotalCostMilli int64      `json:"total_cost_milli"`
	FailReason     string     `json:"fail_reason,omitempty"`
	FailAdvice     string     `json:"fail_advice,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
	Shards         []*Shard   `json:"shards"`
}

// BillingEntry 是分片计费留档，Key 保证幂等（同分片只记一次）。
type BillingEntry struct {
	Key       string    `json:"key"` // taskID#shardIndex
	TaskID    string    `json:"task_id"`
	TaskName  string    `json:"task_name"`
	Shard     int       `json:"shard"`
	Tokens    int        `json:"tokens"`
	CostMilli int64     `json:"cost_milli"`
	BilledAt  time.Time `json:"billed_at"`
}

type diskState struct {
	Tasks   map[string]*Task   `json:"tasks"`
	Billing []BillingEntry     `json:"billing"`
}

// Store 是带互斥锁的内存状态，变更后整体落盘到 JSON 文件（写临时文件再 rename，保证原子性）。
type Store struct {
	mu      sync.Mutex
	dir     string
	tasks   map[string]*Task
	billing []BillingEntry
	billed  map[string]bool
}

func OpenStore(dir string) (*Store, error) {
	s := &Store{dir: dir, tasks: map[string]*Task{}, billed: map[string]bool{}}
	data, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var ds diskState
	if err := json.Unmarshal(data, &ds); err != nil {
		return nil, fmt.Errorf("解析 state.json: %w", err)
	}
	s.tasks = ds.Tasks
	if s.tasks == nil {
		s.tasks = map[string]*Task{}
	}
	s.billing = ds.Billing
	for _, e := range ds.Billing {
		s.billed[e.Key] = true
	}
	return s, nil
}

// persist 必须在持有锁时调用。
func (s *Store) persistLocked() error {
	ds := diskState{Tasks: s.tasks, Billing: s.billing}
	data, err := json.MarshalIndent(ds, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, "state.json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, "state.json"))
}

func (s *Store) AddTask(t *Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasks[t.ID] = t
	return s.persistLocked()
}

func (s *Store) GetTask(id string) (*Task, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[id]
	return t, ok
}

func (s *Store) ListTasks() []*Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Task, 0, len(s.tasks))
	for _, t := range s.tasks {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Store) Billing() []BillingEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]BillingEntry, len(s.billing))
	copy(out, s.billing)
	return out
}

// billShardLocked 幂等记账：同一分片键只入账一次，崩溃重放不会重复计费。
func (s *Store) billShardLocked(t *Task, sh *Shard) {
	key := fmt.Sprintf("%s#%d", t.ID, sh.Index)
	if s.billed[key] {
		return
	}
	s.billed[key] = true
	s.billing = append(s.billing, BillingEntry{
		Key: key, TaskID: t.ID, TaskName: t.Name, Shard: sh.Index,
		Tokens: sh.Tokens, CostMilli: sh.CostMilli, BilledAt: time.Now(),
	})
}
