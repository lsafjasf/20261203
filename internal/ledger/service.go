package ledger

import (
	"crypto/rand"
	"encoding/hex"
	"sort"
	"strings"
	"time"
)

// Service 组合 JSON 存储与本地 mock，承载导入、映射、重算、升级与说明维护用例。
type Service struct {
	store *Store
	mock  *MockProvider
}

// NewService 创建服务。
func NewService(store *Store, mock *MockProvider) *Service {
	if mock == nil {
		mock = NewMock()
	}
	return &Service{store: store, mock: mock}
}

// Store 暴露底层存储（主要供 HTTP 层做只读装配）。
func (svc *Service) Store() *Store { return svc.store }

// Mock 暴露本地 mock。
func (svc *Service) Mock() *MockProvider { return svc.mock }

// Bootstrap 在数据目录为空时自动导入内置示例清单，保证服务启动即有完整映射。
// 已有数据时不做任何覆盖。
func (svc *Service) Bootstrap(seedManifest []byte) (*ImportResult, bool, error) {
	svc.store.mu.RLock()
	empty := len(svc.store.Apps) == 0
	svc.store.mu.RUnlock()
	if !empty || len(seedManifest) == 0 {
		return nil, false, nil
	}
	res, err := svc.ImportManifest(seedManifest, "seed")
	if err != nil {
		return nil, false, err
	}
	return res, true, nil
}

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

func newID(prefix string) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return prefix + "-" + time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(b[:])
}

// sanitizeID 把依赖名转成可用于快照 ID 的安全片段。
func sanitizeID(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func dedupeSorted(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	out := append([]string(nil), in...)
	sort.Strings(out)
	uniq := out[:0]
	for i, v := range out {
		if i == 0 || out[i-1] != v {
			uniq = append(uniq, v)
		}
	}
	return uniq
}

// NoteInput 是批量说明写入的单项。
type NoteInput struct {
	AppID   string `json:"appId"`
	DepName string `json:"depName"`
	Text    string `json:"text"`
	Source  string `json:"source,omitempty"`
	Actor   string `json:"updatedBy,omitempty"`
}

// BatchNotesResult 报告批量写入结果，被保护的人工说明逐项返回。
type BatchNotesResult struct {
	Applied       int      `json:"applied"`
	Protected     int      `json:"protected"`
	ProtectedKeys []string `json:"protectedKeys"`
	Keys          []string `json:"keys"`
}

// SaveManualNote 由用户在清单页显式编辑单条用途说明：始终写为 manual。
func (svc *Service) SaveManualNote(appID, depName, text, actor string) (*UsageNote, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, ErrInvalidInput("用途说明不能为空")
	}
	svc.store.mu.Lock()
	defer svc.store.mu.Unlock()
	if !svc.hasMappingLocked(appID, depName) {
		return nil, ErrNotFound("映射不存在: " + noteKey(appID, depName))
	}
	key := noteKey(appID, depName)
	note := &UsageNote{
		Key: key, AppID: appID, DepName: depName, Text: text,
		Source: NoteSourceManual, UpdatedBy: actor, UpdatedAt: nowUTC(),
	}
	if old, ok := svc.store.Notes[key]; ok {
		note.UpdatedAt = old.UpdatedAt
	}
	svc.store.Notes[key] = note
	if err := svc.store.persistNotes(); err != nil {
		return nil, err
	}
	return note, nil
}

// BatchUpsertNotes 是批量说明操作：已有 manual 说明一律跳过且不覆盖。
func (svc *Service) BatchUpsertNotes(items []NoteInput) (*BatchNotesResult, error) {
	res := &BatchNotesResult{ProtectedKeys: []string{}, Keys: []string{}}
	svc.store.mu.Lock()
	defer svc.store.mu.Unlock()
	for _, in := range items {
		in.Text = strings.TrimSpace(in.Text)
		if in.AppID == "" || in.DepName == "" || in.Text == "" {
			continue
		}
		key := noteKey(in.AppID, in.DepName)
		if existing, ok := svc.store.Notes[key]; ok && existing.Source == NoteSourceManual {
			res.Protected++
			res.ProtectedKeys = append(res.ProtectedKeys, key)
			continue
		}
		source := in.Source
		if source != NoteSourceManual {
			source = NoteSourceImport
		}
		svc.store.Notes[key] = &UsageNote{
			Key: key, AppID: in.AppID, DepName: in.DepName, Text: in.Text,
			Source: source, UpdatedBy: in.Actor, UpdatedAt: nowUTC(),
		}
		res.Applied++
		res.Keys = append(res.Keys, key)
	}
	if err := svc.store.persistNotes(); err != nil {
		return nil, err
	}
	res.ProtectedKeys = dedupeSorted(res.ProtectedKeys)
	res.Keys = dedupeSorted(res.Keys)
	return res, nil
}

func (svc *Service) hasMappingLocked(appID, depName string) bool {
	for _, m := range svc.store.Mappings {
		if m.AppID == appID && m.DepName == depName {
			return true
		}
	}
	return false
}

// 领域错误类型，HTTP 层据此映射状态码。
type DomainError struct {
	Code    string
	Message string
}

func (e *DomainError) Error() string { return e.Message }

func ErrNotFound(msg string) error     { return &DomainError{Code: "not_found", Message: msg} }
func ErrInvalidInput(msg string) error { return &DomainError{Code: "invalid_input", Message: msg} }

// IsNotFound 报告错误是否为未找到。
func IsNotFound(err error) bool {
	de, ok := err.(*DomainError)
	return ok && de.Code == "not_found"
}

// IsInvalidInput 报告错误是否为输入非法。
func IsInvalidInput(err error) bool {
	de, ok := err.(*DomainError)
	return ok && de.Code == "invalid_input"
}
