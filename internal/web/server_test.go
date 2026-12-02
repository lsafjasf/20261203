package web_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"prapproval/internal/service"
	"prapproval/internal/store"
	"prapproval/internal/web"
)

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return web.New(service.New(st))
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	payload := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &payload)
	return rec.Code, payload
}

func TestHTTPEndToEndApprovalAndStaticAssets(t *testing.T) {
	h := newTestHandler(t)

	code, health := doJSON(t, h, http.MethodGet, "/api/health", nil)
	if code != http.StatusOK || health["ok"] != true {
		t.Fatalf("health 异常: code=%d body=%v", code, health)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "采购申请审批台") {
		t.Fatalf("首页应返回原生 HTML: code=%d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/app.js", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "fetch(") {
		t.Fatalf("/app.js 应可访问: code=%d", rec.Code)
	}

	code, created := doJSON(t, h, http.MethodPost, "/api/requisitions", map[string]any{
		"title": "HTTP 端到端申请", "applicant_id": "u_wu",
		"budget_version_id": "BG-OFF-2026-v1", "candidate_id": "path-fast",
		"items": []map[string]any{{"sku": "SKU-PAPER-A4", "quantity": 3}},
	})
	if code != http.StatusCreated {
		t.Fatalf("创建应 201: code=%d body=%v", code, created)
	}
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatalf("未返回申请 ID: %v", created)
	}

	code, errBody := doJSON(t, h, http.MethodPost, "/api/requisitions/"+id+"/approve",
		map[string]any{"approver_id": "u_wang", "decision": "approve", "comment": "越权"})
	if code != http.StatusForbidden || errBody["error"] != "not_current_approver" {
		t.Fatalf("越权审批应 403: code=%d body=%v", code, errBody)
	}

	code, detail := doJSON(t, h, http.MethodPost, "/api/requisitions/"+id+"/approve",
		map[string]any{"approver_id": "u_zhang", "decision": "approve", "comment": "HTTP 部门同意"})
	if code != http.StatusOK || detail["status"] != "pending" {
		t.Fatalf("张敏审批后应仍 pending: code=%d body=%v", code, detail)
	}

	code, detail = doJSON(t, h, http.MethodPost, "/api/requisitions/"+id+"/approve",
		map[string]any{"approver_id": "u_li", "decision": "approve", "comment": "HTTP 财务通过"})
	if code != http.StatusOK || detail["status"] != "approved" {
		t.Fatalf("李伟审批后应 approved: code=%d body=%v", code, detail)
	}

	code, dup := doJSON(t, h, http.MethodPost, "/api/requisitions/"+id+"/approve",
		map[string]any{"approver_id": "u_li", "decision": "approve", "comment": "重复"})
	if code != http.StatusConflict || dup["error"] != "duplicate_approval" {
		t.Fatalf("重复审批应 409 duplicate_approval: code=%d body=%v", code, dup)
	}

	code, paths := doJSON(t, h, http.MethodPost, "/api/mock/path-candidates",
		map[string]any{"items": []map[string]any{{"sku": "SKU-SRV-R7", "quantity": 1}}})
	if code != http.StatusOK {
		t.Fatalf("路径候选应 200: code=%d body=%v", code, paths)
	}
	candidates, _ := paths["candidates"].([]any)
	if len(candidates) < 2 {
		t.Fatalf("服务器采购应返回多个候选: %v", paths)
	}
}

func TestHTTPSWithdrawReleasesViaAPI(t *testing.T) {
	h := newTestHandler(t)
	_, created := doJSON(t, h, http.MethodPost, "/api/requisitions", map[string]any{
		"title": "HTTP 撤回", "applicant_id": "u_chen",
		"budget_version_id": "BG-RD-2026-v1", "candidate_id": "path-fast",
		"items": []map[string]any{{"sku": "SKU-PAPER-A4", "quantity": 2}},
	})
	id, _ := created["id"].(string)

	code, withdrawn := doJSON(t, h, http.MethodPost, "/api/requisitions/"+id+"/withdraw",
		map[string]any{"applicant_id": "u_chen"})
	if code != http.StatusOK || withdrawn["status"] != "withdrawn" {
		t.Fatalf("撤回应成功: code=%d body=%v", code, withdrawn)
	}
	code, again := doJSON(t, h, http.MethodPost, "/api/requisitions/"+id+"/withdraw",
		map[string]any{"applicant_id": "u_chen"})
	if code != http.StatusConflict || again["error"] != "withdraw_conflict" {
		t.Fatalf("重复撤回应 409: code=%d body=%v", code, again)
	}
}
