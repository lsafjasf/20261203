package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestHTTPServer(t *testing.T) (*httptest.Server, *Service) {
	t.Helper()
	svc, dir := newSeedService(t)
	handler := newServer(svc, dir)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server, svc
}

func jsonRequest(t *testing.T, method, url string, body any) (int, map[string]any, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	decoded := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &decoded)
	}
	return response.StatusCode, decoded, raw
}

func TestStaticPageAndAssetsServed(t *testing.T) {
	server, _ := newTestHTTPServer(t)
	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("get index: %v", err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("index status = %d", response.StatusCode)
	}
	if !strings.Contains(string(body), "课程编排台") || !strings.Contains(string(body), "actions.js") {
		t.Fatal("index page missing expected Chinese UI or script")
	}

	for _, asset := range []string{"/api.js", "/render.js", "/render-chapters.js", "/actions.js", "/styles.css"} {
		assetResponse, err := http.Get(server.URL + asset)
		if err != nil {
			t.Fatalf("get %s: %v", asset, err)
		}
		_, _ = io.Copy(io.Discard, assetResponse.Body)
		assetResponse.Body.Close()
		if assetResponse.StatusCode != http.StatusOK {
			t.Errorf("asset %s status = %d", asset, assetResponse.StatusCode)
		}
	}
}

func TestHTTPFlowPublishCycleBlockAndRollback(t *testing.T) {
	server, svc := newTestHTTPServer(t)

	status, state, _ := jsonRequest(t, http.MethodGet, server.URL+"/api/state", nil)
	if status != http.StatusOK || state["course"] == nil {
		t.Fatalf("state status=%d body=%v", status, state)
	}

	status, published, _ := jsonRequest(t, http.MethodPost, server.URL+"/api/publish", nil)
	if status != http.StatusOK {
		t.Fatalf("initial publish status=%d body=%v", status, published)
	}
	publishedValidation, _ := published["validation"].(map[string]any)
	if publishedValidation["ok"] != true {
		t.Fatalf("seed publish validation not ok: %v", publishedValidation)
	}

	cycleBody := map[string]any{
		"prerequisiteIds": []string{"ch-02", "ch-04"},
	}
	status, updated, _ := jsonRequest(t, http.MethodPut, server.URL+"/api/chapters/ch-03", cycleBody)
	if status != http.StatusOK {
		t.Fatalf("update chapter status=%d body=%v", status, updated)
	}

	status, blocked, raw := jsonRequest(t, http.MethodPost, server.URL+"/api/publish", nil)
	if status != http.StatusConflict {
		t.Fatalf("cycle publish status = %d, want 409; body=%s", status, raw)
	}
	validation, ok := blocked["validation"].(map[string]any)
	if !ok || validation["ok"] != false {
		t.Fatalf("blocked response missing validation: %v", blocked)
	}
	issues, _ := validation["issues"].([]any)
	hasCycle := false
	for _, item := range issues {
		issue, _ := item.(map[string]any)
		if issue["code"] == "cycle_detected" {
			hasCycle = true
		}
	}
	if !hasCycle {
		t.Fatalf("cycle issue not returned: %v", issues)
	}

	seedVersionID := svc.GetState().Versions[0].ID
	status, rollback, _ := jsonRequest(t, http.MethodPost, server.URL+"/api/versions/"+seedVersionID+"/rollback", nil)
	if status != http.StatusOK {
		t.Fatalf("rollback status=%d body=%v", status, rollback)
	}
	status, republished, _ := jsonRequest(t, http.MethodPost, server.URL+"/api/publish", nil)
	if status != http.StatusOK {
		t.Fatalf("republish after rollback status=%d body=%v", status, republished)
	}

	status, recomputed, _ := jsonRequest(t, http.MethodPost, server.URL+"/api/objectives/recompute", map[string]any{
		"objectiveIds": []string{"obj-goal-4"},
		"reason":       "http-test",
	})
	if status != http.StatusOK {
		t.Fatalf("recompute status=%d body=%v", status, recomputed)
	}
	report, _ := recomputed["report"].(map[string]any)
	if affected, _ := report["affectedChapterIds"].([]any); len(affected) != 3 {
		t.Fatalf("http recompute affected count = %v, want 3", report["affectedChapterIds"])
	}
}

func TestJSONFileEndpointWhitelist(t *testing.T) {
	server, _ := newTestHTTPServer(t)
	status, _, raw := jsonRequest(t, http.MethodGet, server.URL+"/api/files/chapters", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), "ch-01") {
		t.Fatalf("chapters file endpoint status=%d raw=%s", status, raw)
	}
	status, _, _ = jsonRequest(t, http.MethodGet, server.URL+"/api/files/../../etc/passwd", nil)
	if status != http.StatusNotFound {
		t.Fatalf("path traversal status=%d, want 404", status)
	}
}
