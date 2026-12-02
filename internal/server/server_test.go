package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"metricqa/internal/store"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	st := store.New(t.TempDir(), store.SeedData{})
	srv := New(st, t.TempDir())
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, ts
}

func doJSON(t *testing.T, method, url, token string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, url, reader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var data map[string]any
	_ = json.NewDecoder(res.Body).Decode(&data)
	return res.StatusCode, data
}

func TestAskRequiresAuthAndReturnsSources(t *testing.T) {
	_, ts := newTestServer(t)

	if code, _ := doJSON(t, http.MethodGet, ts.URL+"/api/metrics", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("未鉴权期望 401，得到 %d", code)
	}

	code, catalog := doJSON(t, http.MethodGet, ts.URL+"/api/metrics", "token-retail-analyst", nil)
	if code != http.StatusOK {
		t.Fatalf("目录查询期望 200，得到 %d", code)
	}
	snapID := catalog["snapshot"].(map[string]any)["id"].(string)

	code, ask := doJSON(t, http.MethodPost, ts.URL+"/api/ask", "token-retail-analyst",
		map[string]string{"metricId": "gmv", "snapshotId": snapID})
	if code != http.StatusOK {
		t.Fatalf("问答期望 200，得到 %d: %v", code, ask)
	}
	answer := ask["answer"].(map[string]any)
	owner := answer["owner"].(map[string]any)
	if owner["value"] != "李航" {
		t.Fatalf("负责人期望 李航，得到 %v", owner["value"])
	}
	source := owner["source"].(map[string]any)
	if source["system"] != "owner-directory" || source["versionId"] != "gmv-v3" {
		t.Fatalf("负责人来源不完整: %v", source)
	}
}

func TestCaliberRequiresSnapshotAndRollbackStalesHistory(t *testing.T) {
	_, ts := newTestServer(t)

	_, catalog := doJSON(t, http.MethodGet, ts.URL+"/api/metrics", "token-retail-admin", nil)
	snapID := catalog["snapshot"].(map[string]any)["id"].(string)

	code, bad := doJSON(t, http.MethodPost, ts.URL+"/api/caliber", "token-retail-admin",
		map[string]string{"metricId": "gmv"})
	if code != http.StatusBadRequest {
		t.Fatalf("缺 snapshotId 期望 400，得到 %d: %v", code, bad)
	}

	_, caliber := doJSON(t, http.MethodPost, ts.URL+"/api/caliber", "token-retail-admin",
		map[string]string{"metricId": "gmv", "snapshotId": snapID})
	answer := caliber["answer"].(map[string]any)
	if len(answer["sideBySide"].([]any)) != 3 {
		t.Fatal("gmv 应并列展示 3 个版本")
	}
	if answer["explanation"] == "" {
		t.Fatal("口径解释应由本地 mock 返回")
	}

	code, rollback := doJSON(t, http.MethodPost, ts.URL+"/api/admin/rollback", "token-retail-admin",
		map[string]string{"metricId": "gmv", "versionId": "gmv-v2"})
	if code != http.StatusOK {
		t.Fatalf("回滚期望 200，得到 %d: %v", code, rollback)
	}

	_, staleCaliber := doJSON(t, http.MethodPost, ts.URL+"/api/caliber", "token-retail-admin",
		map[string]string{"metricId": "gmv", "snapshotId": snapID})
	if !staleCaliber["answer"].(map[string]any)["stale"].(bool) {
		t.Fatal("回滚后复用旧快照的追问必须标记过期")
	}

	_, history := doJSON(t, http.MethodGet, ts.URL+"/api/history", "token-retail-admin", nil)
	for _, item := range history["answers"].([]any) {
		if !item.(map[string]any)["stale"].(bool) {
			t.Fatal("回滚相关指标的历史答案都应过期")
		}
	}
}

func TestReadOnlyUserForbiddenFromAdmin(t *testing.T) {
	_, ts := newTestServer(t)
	code, _ := doJSON(t, http.MethodPost, ts.URL+"/api/admin/recalc", "token-retail-analyst",
		map[string]string{"metricId": "gmv"})
	if code != http.StatusForbidden {
		t.Fatalf("只读用户重算期望 403，得到 %d", code)
	}
}
