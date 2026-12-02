package ledger

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) (*httptest.Server, *Service) {
	t.Helper()
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	svc := NewService(store, NewMock())
	seed := loadSeedManifest(t)
	if _, err := svc.ImportManifest(seed, "seed"); err != nil {
		t.Fatalf("seed import: %v", err)
	}
	webFS := os.DirFS(filepath.Join("..", "..", "static"))
	h := NewHandler(svc, webFS, seed)
	srv := httptest.NewServer(h.Routes())
	t.Cleanup(srv.Close)
	return srv, svc
}

func httpJSON(t *testing.T, method, url string, body any) (int, map[string]any, []byte) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(b)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	return resp.StatusCode, decoded, raw
}

func TestHTTPHealthAndOverview(t *testing.T) {
	srv, _ := newTestServer(t)
	code, body, _ := httpJSON(t, "GET", srv.URL+"/api/health", nil)
	if code != 200 || body["status"] != "ok" {
		t.Fatalf("health code=%d body=%v", code, body)
	}
	code, ov, _ := httpJSON(t, "GET", srv.URL+"/api/overview", nil)
	if code != 200 {
		t.Fatalf("overview code=%d", code)
	}
	if ov["apps"].(float64) != 4 || ov["mappings"].(float64) != 18 {
		t.Fatalf("overview 计数异常: %v", ov)
	}
}

func TestHTTPManifestMissingLicenseAndFilters(t *testing.T) {
	srv, _ := newTestServer(t)
	code, body, _ := httpJSON(t, "GET", srv.URL+"/api/manifest?status=unknown", nil)
	if code != 200 {
		t.Fatalf("manifest code=%d", code)
	}
	rows := body["rows"].([]any)
	found := false
	for _, item := range rows {
		row := item.(map[string]any)
		if row["depName"] == "github.com/acme/authx" {
			found = true
			if row["status"] != "unknown" {
				t.Fatalf("authx HTTP 状态 = %v", row["status"])
			}
		}
	}
	if !found {
		t.Fatal("unknown 过滤未返回 authx")
	}

	code, _, raw := httpJSON(t, "GET", srv.URL+"/api/manifest?appId=app-cli&relation=transitive", nil)
	if code != 200 || !strings.Contains(string(raw), "config-yaml") || !strings.Contains(string(raw), "zipwrap") {
		t.Fatalf("cli 传递依赖过滤异常 code=%d", code)
	}
}

func TestHTTPNoteEditAndProtection(t *testing.T) {
	srv, _ := newTestServer(t)
	code, body, _ := httpJSON(t, "PUT", srv.URL+"/api/notes", map[string]any{
		"appId": "app-billing", "depName": "github.com/acme/httpkit",
		"text": "通过 API 写入的人工说明", "updatedBy": "tester",
	})
	if code != 200 {
		t.Fatalf("PUT note code=%d body=%v", code, body)
	}
	note := body["note"].(map[string]any)
	if note["source"] != "manual" || note["text"] != "通过 API 写入的人工说明" {
		t.Fatalf("note 回显异常: %v", note)
	}

	// 批量接口遇到已人工说明的键应保护。
	code, batch, _ := httpJSON(t, "POST", srv.URL+"/api/notes/batch", map[string]any{
		"notes": []map[string]any{{
			"appId": "app-billing", "depName": "github.com/acme/httpkit", "text": "批量覆盖",
		}},
	})
	if code != 200 {
		t.Fatalf("batch code=%d", code)
	}
	if batch["protected"].(float64) != 1 {
		t.Fatalf("批量保护计数异常: %v", batch)
	}

	// 不存在的映射键应 404。
	code, _, _ = httpJSON(t, "PUT", srv.URL+"/api/notes", map[string]any{
		"appId": "nope", "depName": "x", "text": "y",
	})
	if code != 404 {
		t.Fatalf("未知映射写说明应 404，实际 %d", code)
	}
}

func TestHTTPUpgradeFlow(t *testing.T) {
	srv, _ := newTestServer(t)
	code, body, _ := httpJSON(t, "POST", srv.URL+"/api/upgrade", map[string]any{
		"depName": "github.com/acme/jsoncodec", "targetVersion": "v1.2.0",
	})
	if code != 200 {
		t.Fatalf("upgrade code=%d body=%v", code, body)
	}
	affected := body["affectedAppIds"].([]any)
	if len(affected) != 3 {
		t.Fatalf("受影响应用数 = %d", len(affected))
	}
	ev := body["event"].(map[string]any)
	if ev["kind"] != "upgrade" {
		t.Fatalf("事件类型异常: %v", ev["kind"])
	}

	// 未知目标版本应 404。
	code, _, _ = httpJSON(t, "POST", srv.URL+"/api/upgrade", map[string]any{
		"depName": "github.com/acme/jsoncodec", "targetVersion": "v9.9.9",
	})
	if code != 404 {
		t.Fatalf("未知升级目标应 404，实际 %d", code)
	}

	// mock 异常与建议接口。
	code, mockBody, _ := httpJSON(t, "GET", srv.URL+"/api/mock/anomalies", nil)
	if code != 200 || len(mockBody["anomalies"].([]any)) < 5 {
		t.Fatalf("mock anomalies 异常 code=%d", code)
	}
	code, sugBody, _ := httpJSON(t, "GET",
		srv.URL+"/api/mock/suggestions?appId=app-billing&depName=github.com/acme/gpl-widget", nil)
	if code != 200 || len(sugBody["suggestions"].([]any)) == 0 {
		t.Fatalf("mock suggestions 异常 code=%d body=%v", code, sugBody)
	}
}

func TestHTTPImportEndpoints(t *testing.T) {
	srv, _ := newTestServer(t)

	// 重新导入内置种子。
	code, body, _ := httpJSON(t, "POST", srv.URL+"/api/import/seed", nil)
	if code != 200 {
		t.Fatalf("import/seed code=%d body=%v", code, body)
	}
	if body["mappings"].(float64) != 18 {
		t.Fatalf("种子重导映射数异常: %v", body["mappings"])
	}

	// 非法 JSON 应 400。
	req, _ := http.NewRequest("POST", srv.URL+"/api/import", strings.NewReader("{not json"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Fatalf("非法导入应 400，实际 %d", resp.StatusCode)
	}

	// 自定义最小清单导入。
	custom := map[string]any{
		"manifestVersion": "1",
		"source":          "test",
		"apps": []map[string]any{{
			"id": "app-demo", "name": "演示应用", "owner": "测试", "language": "go", "distribution": "internal",
			"direct": []map[string]any{{
				"name": "example.com/lib-a", "version": "v0.1.0",
				"license": map[string]string{"spdx": "MIT", "name": "MIT", "version": "1.0"},
				"usage":   "演示用途",
			}, {
				"name": "example.com/lib-nolic", "version": "v0.0.1", "license": nil,
			}},
		}},
		"libraries": []map[string]any{{
			"name": "example.com/lib-a", "version": "v0.1.0",
			"license":  map[string]string{"spdx": "MIT", "name": "MIT", "version": "1.0"},
			"requires": []map[string]any{{"name": "example.com/lib-trans", "version": "v0.2.0"}},
		}, {
			"name": "example.com/lib-trans", "version": "v0.2.0",
			"license": map[string]string{"spdx": "Apache-2.0", "name": "Apache", "version": "2.0"},
		}},
	}
	code, body, _ = httpJSON(t, "POST", srv.URL+"/api/import", custom)
	if code != 200 {
		t.Fatalf("自定义导入 code=%d body=%v", code, body)
	}
	if body["apps"].(float64) != 1 || body["mappings"].(float64) != 3 {
		t.Fatalf("自定义导入映射异常: %v", body)
	}
	// 自定义导入后缺许可证行仍为 unknown。
	code, manifestBody, _ := httpJSON(t, "GET", srv.URL+"/api/manifest?appId=app-demo", nil)
	if code != 200 {
		t.Fatalf("manifest code=%d", code)
	}
	for _, item := range manifestBody["rows"].([]any) {
		row := item.(map[string]any)
		if row["depName"] == "example.com/lib-nolic" && row["status"] != "unknown" {
			t.Fatalf("自定义清单缺许可证状态 = %v", row["status"])
		}
	}
}

func TestHTTPServesNativeFrontend(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("index status=%d", resp.StatusCode)
	}
	raw, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(raw, []byte("依赖清单与许可证治理台")) {
		t.Fatal("首页 HTML 内容不符")
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("首页 Content-Type = %q", ct)
	}

	for _, path := range []string{"/app.js", "/styles.css"} {
		r, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != 200 {
			t.Fatalf("%s status=%d", path, r.StatusCode)
		}
	}

	// 未知 /api 路径返回 JSON 404。
	code, body, _ := httpJSON(t, "GET", srv.URL+"/api/does-not-exist", nil)
	if code != 404 || body["error"] == nil {
		t.Fatalf("API 404 异常 code=%d body=%v", code, body)
	}
}
