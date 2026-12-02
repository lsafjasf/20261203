package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lsafjasf/auditserver/internal/service"
	"github.com/lsafjasf/auditserver/internal/store"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	svc, err := service.New(store.New(t.TempDir()), true)
	if err != nil {
		t.Fatalf("service.New: %v", err)
	}
	return New(svc).Handler()
}

func TestListConflictApplications(t *testing.T) {
	srv := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/applications?conflict=true", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码=%d", rec.Code)
	}
	var body struct {
		Applications []map[string]any `json:"applications"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, app := range body.Applications {
		if app["hasConflict"] != true {
			t.Fatalf("冲突筛选返回了无冲突申请: %v", app)
		}
	}
	if len(body.Applications) != 2 {
		t.Fatalf("种子数据应有 2 个冲突申请，实际 %d", len(body.Applications))
	}
}

func TestRoleMaskingHeader(t *testing.T) {
	srv := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/applications/APP-0001", nil)
	req.Header.Set("X-Role", "applicant")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码=%d", rec.Code)
	}
	body := rec.Body.String()
	if bytes.Contains(rec.Body.Bytes(), []byte("13800138000")) {
		t.Fatal("申请人视图不应返回手机号明文")
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("张伟")) {
		t.Fatal("公开字段姓名应保持明文")
	}
	_ = body
}

func TestConfirmConflictReturns409(t *testing.T) {
	srv := newTestServer(t)

	send := func(version int) *httptest.ResponseRecorder {
		payload := map[string]any{
			"field": "company", "value": "星河科技",
			"reviewer": "r1", "version": version,
			"evidence": []string{"MAT-001"},
		}
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost,
			"/api/applications/APP-0001/confirm", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	if rec := send(1); rec.Code != http.StatusOK {
		t.Fatalf("首次确认应成功，状态码=%d body=%s", rec.Code, rec.Body.String())
	}
	rec := send(1)
	if rec.Code != http.StatusConflict {
		t.Fatalf("旧版本并发提交应返回 409，实际 %d", rec.Code)
	}
}

func TestWithdrawEndpoint(t *testing.T) {
	srv := newTestServer(t)
	raw, _ := json.Marshal(map[string]string{
		"materialId": "MAT-006", "actor": "admin", "note": "测试撤回",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/materials/withdraw", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("撤回状态码=%d body=%s", rec.Code, rec.Body.String())
	}
}
