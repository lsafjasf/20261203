package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store 持有配置与运行时状态；mu 保护 state 的全部读写。
type Store struct {
	mu      sync.Mutex
	dataDir string
	cfg     *Config
	state   *State
}

// NewStore 加载 data/ 下的 JSON 配置与 data/state.json 运行时状态。
func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	cfg, err := LoadConfig(dataDir)
	if err != nil {
		return nil, err
	}
	s := &Store{dataDir: dataDir, cfg: cfg}
	raw, err := os.ReadFile(filepath.Join(dataDir, "state.json"))
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &s.state); err != nil {
			return nil, fmt.Errorf("parse state.json: %w", err)
		}
		if s.state.PolicyStatus == nil {
			s.state.PolicyStatus = map[string]string{}
		}
		s.ensureRegistryLocked()
	case errors.Is(err, os.ErrNotExist):
		s.state = FreshState(cfg)
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	return s, nil
}

// FreshState 依据 JSON 配置的 current 指针构造初始运行时状态。
func FreshState(cfg *Config) *State {
	return &State{
		Registry:     cfg.Policies.Current,
		PolicyStatus: map[string]string{},
		Drafts:       []*Draft{},
		Applications: []*Application{},
		Exceptions:   []*Exception{},
		Reviews:      []*ReviewCase{},
		Events:       []AuditEvent{},
	}
}

func (s *Store) Config() *Config { return s.cfg }

func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dataDir, "state.json.tmp")
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dataDir, "state.json"))
}

// Snapshot 返回状态的深拷贝，供 HTTP 层在锁外安全序列化。
func (s *Store) Snapshot() *State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneJSON(s.state)
}

func cloneJSON[T any](in *T) *T {
	raw, err := json.Marshal(in)
	if err != nil {
		panic(err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return &out
}

func nowTime() time.Time { return time.Now() }

func nowRFC() string { return time.Now().Format(time.RFC3339) }

func todayDate() string { return time.Now().Format("2006-01-02") }

func dateAfterDays(days int) string {
	return time.Now().AddDate(0, 0, days).Format("2006-01-02")
}

// nextID 生成全局递增业务编号。调用方必须持有锁。
func (s *Store) nextID(prefix string) string {
	s.state.Seq++
	return fmt.Sprintf("%s-%04d", prefix, s.state.Seq)
}

func (s *Store) addAuditLocked(kind, message string, detail map[string]any) AuditEvent {
	ev := AuditEvent{ID: s.nextID("EV"), At: nowRFC(), Kind: kind, Message: message, Detail: detail}
	s.state.Events = append(s.state.Events, ev)
	return ev
}

func appendHistory(list *[]HistoryEvent, s *Store, typ, message string, actor ...string) {
	actorName := ""
	if len(actor) > 0 {
		actorName = actor[0]
	}
	*list = append(*list, HistoryEvent{ID: s.nextID("H"), At: nowRFC(), Type: typ, Message: message, Actor: actorName})
}

// HTTPError 携带 HTTP 状态码与中文提示。
type HTTPError struct {
	Status int
	Msg    string
}

func (e *HTTPError) Error() string { return e.Msg }

func badRequest(format string, args ...any) *HTTPError {
	return &HTTPError{Status: 400, Msg: fmt.Sprintf(format, args...)}
}

func notFound(format string, args ...any) *HTTPError {
	return &HTTPError{Status: 404, Msg: fmt.Sprintf(format, args...)}
}

func conflict(format string, args ...any) *HTTPError {
	return &HTTPError{Status: 409, Msg: fmt.Sprintf(format, args...)}
}
