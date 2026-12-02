package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"defectreview/internal/service"
)

func newTestServer(t *testing.T) (*httptest.Server, *service.Service) {
	t.Helper()
	svc, err := service.New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	web := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>test</title>")},
	}
	server := httptest.NewServer(New(svc, web))
	t.Cleanup(server.Close)
	return server, svc
}

func requestJSON(t *testing.T, method, url string, body any) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, raw
}

func TestStaticAndHealth(t *testing.T) {
	server, _ := newTestServer(t)
	resp, body := requestJSON(t, http.MethodGet, server.URL+"/", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "test") {
		t.Fatalf("static: status=%d body=%q", resp.StatusCode, body)
	}
	if policy := resp.Header.Get("Content-Security-Policy"); !strings.Contains(policy, "default-src 'self'") {
		t.Fatalf("missing CSP: %q", policy)
	}
	resp, body = requestJSON(t, http.MethodGet, server.URL+"/api/health", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"status":"ok"`) {
		t.Fatalf("health: status=%d body=%q", resp.StatusCode, body)
	}
}

func TestIntakeReviewExportAndErrors(t *testing.T) {
	server, _ := newTestServer(t)
	resp, body := requestJSON(t, http.MethodPost, server.URL+"/api/intake", map[string]any{
		"from":    "qa@example.com",
		"subject": "导出报表一直转圈",
		"body":    "点击导出后请求超时。",
		"fields":  map[string]string{"component": "报表中心"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("intake status=%d body=%s", resp.StatusCode, body)
	}
	var intake service.IntakeResult
	if err := json.Unmarshal(body, &intake); err != nil {
		t.Fatal(err)
	}
	if !intake.Created || intake.ReportID == "" {
		t.Fatalf("unexpected intake result: %#v", intake)
	}
	resp, body = requestJSON(t, http.MethodGet, server.URL+"/api/reports/"+intake.ReportID, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("detail status=%d body=%s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "报表中心") {
		t.Fatalf("detail missing component: %s", body)
	}
	resp, _ = requestJSON(t, http.MethodPost, server.URL+"/api/reports/"+intake.ReportID+"/review", map[string]any{
		"actor":     "alice",
		"decisions": []map[string]any{{"field": "component", "action": "lock"}},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("locking component should succeed, got %d", resp.StatusCode)
	}
	resp, _ = requestJSON(t, http.MethodPost, server.URL+"/api/reports/"+intake.ReportID+"/review", map[string]any{
		"actor":     "alice",
		"decisions": []map[string]any{{"field": "severity", "action": "lock"}},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("locking empty severity should return 400, got %d", resp.StatusCode)
	}
	resp, _ = requestJSON(t, http.MethodGet, server.URL+"/api/reports/"+intake.ReportID+"/export", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("export status=%d disposition=%q", resp.StatusCode, resp.Header.Get("Content-Disposition"))
	}
	resp, body = requestJSON(t, http.MethodGet, server.URL+"/api/reports/does-not-exist", nil)
	if resp.StatusCode != http.StatusNotFound || !strings.Contains(string(body), `"code":"not_found"`) {
		t.Fatalf("not found: status=%d body=%s", resp.StatusCode, body)
	}
	resp, body = requestJSON(t, http.MethodPost, server.URL+"/api/intake", map[string]any{})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), `"code":"invalid"`) {
		t.Fatalf("invalid intake: status=%d body=%s", resp.StatusCode, body)
	}
}

func TestBatchIntakeAndEvidenceDownload(t *testing.T) {
	server, _ := newTestServer(t)
	resp, body := requestJSON(t, http.MethodPost, server.URL+"/api/intake", map[string]any{
		"emails": []map[string]any{
			{"from": "a@example.com", "subject": "搜索结果偶发为空", "body": "搜索无结果。"},
			{"from": "b@example.com", "subject": "Re: 搜索结果偶发为空", "body": "再次反馈。"},
		},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("batch intake: status=%d body=%s", resp.StatusCode, body)
	}
	var batch struct {
		Results []service.IntakeResult `json:"results"`
		Errors  []map[string]any       `json:"errors"`
	}
	if err := json.Unmarshal(body, &batch); err != nil {
		t.Fatal(err)
	}
	if len(batch.Results) != 2 || len(batch.Errors) != 0 {
		t.Fatalf("unexpected batch: %#v", batch)
	}
	if !batch.Results[1].Duplicate || batch.Results[1].ReportID != batch.Results[0].ReportID {
		t.Fatalf("expected duplicate batch result, got %#v", batch.Results)
	}
	reportID := batch.Results[0].ReportID
	resp, body = requestJSON(t, http.MethodPost, server.URL+"/api/reports/"+reportID+"/evidence", map[string]any{
		"name":    "console.txt",
		"note":    "控制台日志",
		"data":    "cmVxdWVzdCBmYWlsZWQ=",
		"addedBy": "alice",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("evidence: status=%d body=%s", resp.StatusCode, body)
	}
	var evidence struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &evidence); err != nil {
		t.Fatal(err)
	}
	resp, body = requestJSON(t, http.MethodGet, server.URL+"/api/evidence/"+evidence.ID+"/download", nil)
	if resp.StatusCode != http.StatusOK || string(body) != "request failed" {
		t.Fatalf("download: status=%d body=%q", resp.StatusCode, body)
	}
}
