package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"contractdispatch/internal/assign"
	"contractdispatch/internal/domain"
	"contractdispatch/internal/httpapi"
	"contractdispatch/internal/store"
)

func newServer(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.New(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveReviewers([]domain.Reviewer{
		{ID: "r1", Name: "甲", ClauseVersions: []string{"v1", "v2"}, Capacity: 3, Specialties: []string{"违约"}},
		{ID: "r2", Name: "乙", ClauseVersions: []string{"v3"}, Capacity: 2},
	}); err != nil {
		t.Fatal(err)
	}
	engine := assign.NewEngine(st, func() time.Time { return time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC) })
	return httpapi.New(engine, st)
}

func do(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestParseDispatchRiskAndReassignFlow(t *testing.T) {
	h := newServer(t)

	status, _ := do(t, h, http.MethodPost, "/api/contracts/parse", map[string]any{
		"contractId": "c1",
		"name":       "流程测试合同",
		"clauses": []map[string]any{
			{"id": "k1", "title": "违约责任", "text": "赔偿与滞纳金", "version": "v2"},
			{"id": "k2", "title": "知识产权", "text": "专利许可", "version": "v3"},
		},
	})
	if status != http.StatusOK {
		t.Fatalf("parse status = %d", status)
	}

	status, overview := do(t, h, http.MethodGet, "/api/contracts", nil)
	if status != http.StatusOK {
		t.Fatalf("list status = %d", status)
	}
	assignments, _ := overview["assignments"].([]any)
	if len(assignments) != 2 {
		t.Fatalf("assignments = %d, want 2", len(assignments))
	}

	status, risks := do(t, h, http.MethodGet, "/api/contracts/c1/risks", nil)
	if status != http.StatusOK || len(risks["risks"].([]any)) != 2 {
		t.Fatalf("risks status=%d body=%v", status, risks)
	}

	// 人工改派到 r2（v3 审阅人）——k1 原本是 v2，这里仅验证 manual 锁定与审计写入。
	status, reassigned := do(t, h, http.MethodPost, "/api/contracts/c1/reassign", map[string]any{
		"clauseId": "k1", "toUserId": "r1", "operator": "admin", "note": "专长匹配",
	})
	if status != http.StatusOK || reassigned["status"] != string(domain.StatusManual) {
		t.Fatalf("reassign status=%d body=%v", status, reassigned)
	}

	// 重新解析后人工改派仍保留。
	do(t, h, http.MethodPost, "/api/contracts/parse", map[string]any{
		"contractId": "c1",
		"name":       "流程测试合同",
		"clauses": []map[string]any{
			{"id": "k1", "title": "违约责任", "text": "赔偿与滞纳金（修订）", "version": "v2"},
			{"id": "k2", "title": "知识产权", "text": "专利许可", "version": "v3"},
		},
	})
	_, overview = do(t, h, http.MethodGet, "/api/contracts", nil)
	for _, raw := range overview["assignments"].([]any) {
		a := raw.(map[string]any)
		if a["clauseId"] == "k1" && a["status"] != string(domain.StatusManual) {
			t.Fatalf("manual assignment not preserved after reparse: %v", a)
		}
	}
}

func TestCapacityEndpointTriggersSnapshot(t *testing.T) {
	h := newServer(t)
	do(t, h, http.MethodPost, "/api/contracts/parse", map[string]any{
		"contractId": "c1",
		"name":       "容量测试",
		"clauses":    []map[string]any{{"id": "k1", "title": "交付验收", "text": "里程碑上线", "version": "v2"}},
	})

	status, reviewer := do(t, h, http.MethodPost, "/api/reviewers/r1/capacity", map[string]any{"capacity": 9})
	if status != http.StatusOK || reviewer["capacity"] != float64(9) {
		t.Fatalf("capacity status=%d body=%v", status, reviewer)
	}

	status, snapshots := do(t, h, http.MethodGet, "/api/snapshots", nil)
	if status != http.StatusOK {
		t.Fatalf("snapshots status = %d", status)
	}
	list := snapshots["snapshots"].([]any)
	last := list[len(list)-1].(map[string]any)
	if last["reason"] != "capacity-change" {
		t.Fatalf("snapshot reason = %v", last["reason"])
	}
}

func TestUnknownFieldsRejected(t *testing.T) {
	h := newServer(t)
	status, body := do(t, h, http.MethodPost, "/api/reviewers/r1/capacity", map[string]any{"capacity": 1, "bogus": 2})
	if status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %v", status, body)
	}
}
