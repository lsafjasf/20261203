package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"apidiff/internal/registry"
	"apidiff/internal/scan"
	"apidiff/mock"
)

func newTestServer(t *testing.T) (*httptest.Server, *registry.Store) {
	t.Helper()
	interfaces, err := mock.Load()
	if err != nil {
		t.Fatal(err)
	}
	store := registry.NewStore(filepath.Join(t.TempDir(), "registry.json"))
	if _, err := scan.Run(interfaces, store); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(store, interfaces).Handler())
	t.Cleanup(srv.Close)
	return srv, store
}

func postJSON(t *testing.T, url string, payload any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(payload)
	res, err := http.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("响应解析失败: %v", err)
	}
	if res.StatusCode >= 400 {
		t.Fatalf("%s 返回 %d: %v", url, res.StatusCode, body["error"])
	}
	return body
}

func TestEndToEndFlow(t *testing.T) {
	srv, _ := newTestServer(t)

	postJSON(t, srv.URL+"/api/callers", map[string]string{
		"id": "checkout", "name": "结算", "team": "pay",
		"currentVersion": "v1.0.0",
	})

	res, err := http.Get(srv.URL + "/api/registry")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var reg map[string]any
	if err := json.NewDecoder(res.Body).Decode(&reg); err != nil {
		t.Fatal(err)
	}
	impacts, _ := reg["impacts"].([]any)
	if len(impacts) == 0 {
		t.Fatal("v1 调用方应存在破坏性影响")
	}

	first := impacts[0].(map[string]any)
	fp, _ := first["fingerprint"].(string)
	postJSON(t, srv.URL+"/api/judgments", map[string]any{
		"fingerprint": fp, "falsePositive": true,
		"residualRisk": "网关已兼容", "reviewedBy": "qa",
	})

	upgraded := postJSON(t, srv.URL+"/api/callers/upgrade", map[string]string{
		"callerId": "checkout", "newVersion": "v2.0.0",
	})
	summary, _ := upgraded["summary"].(map[string]any)
	if summary["impacts_resolved"].(float64) < 1 {
		t.Fatal("升级后应至少撤销一条对应影响")
	}
	if summary["impacts_false_positive"].(float64) != 1 {
		t.Fatal("人工误报必须保留，不能被升级撤销")
	}

	// 重扫后人工判断仍在。
	postJSON(t, srv.URL+"/api/scan", nil)
	res2, err := http.Get(srv.URL + "/api/registry")
	if err != nil {
		t.Fatal(err)
	}
	defer res2.Body.Close()
	var after map[string]any
	if err := json.NewDecoder(res2.Body).Decode(&after); err != nil {
		t.Fatal(err)
	}
	if after["summary"].(map[string]any)["manualJudgments"].(float64) != 1 {
		t.Fatal("重新扫描覆盖了人工判断")
	}
}

func TestStaticIndexServed(t *testing.T) {
	srv, _ := newTestServer(t)
	res, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("静态页状态码 %d", res.StatusCode)
	}
}

func TestRegisterConflict(t *testing.T) {
	srv, _ := newTestServer(t)
	payload := map[string]string{"id": "dup", "currentVersion": "v1.0.0"}
	postJSON(t, srv.URL+"/api/callers", payload)

	raw, _ := json.Marshal(payload)
	res, err := http.Post(srv.URL+"/api/callers", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("重复登记应返回 409，得到 %d", res.StatusCode)
	}
}
