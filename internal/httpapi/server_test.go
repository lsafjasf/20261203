package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"specdiff/internal/mockdata"
	"specdiff/internal/service"
	"specdiff/internal/store"
	"specdiff/web"
)

func testHandler(t *testing.T) (*httpapiTestClient, string) {
	t.Helper()
	catalog, err := mockdata.Load(filepath.Join("..", "..", "mock", "catalog.json"))
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	dataDir := t.TempDir()
	persistence, err := store.New(dataDir, catalog)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := New(service.New(persistence, catalog), nil, logger)
	return &httpapiTestClient{handler: handler, t: t}, dataDir
}

type httpapiTestClient struct {
	handler http.Handler
	t       *testing.T
}

func (c *httpapiTestClient) request(method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	request := httptest.NewRequest(method, path, reader)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	c.handler.ServeHTTP(response, request)
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		c.t.Fatalf("decode response %s: %v", response.Body.String(), err)
	}
	return response, payload
}

func TestCompareAPIReportsMixedVersions(t *testing.T) {
	client, _ := testHandler(t)
	response, payload := client.request(http.MethodPost, "/api/compare", map[string]any{
		"productId":     "prod-atlas",
		"baselineId":    "baseline-nova-legacy",
		"specVersionId": "spec-2026.11",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String())
	}
	data := payload["data"].(map[string]any)
	if data["status"] != "incomparable" || data["reason"] != "mixed_versions" {
		t.Fatalf("expected incomparable response: %+v", data)
	}
}

func TestConclusionAPIRejectsMixedVersions(t *testing.T) {
	client, _ := testHandler(t)
	response, payload := client.request(http.MethodPost, "/api/conclusions", map[string]any{
		"productId":     "prod-atlas",
		"baselineId":    "baseline-nova-legacy",
		"specVersionId": "spec-2026.11",
		"fieldKey":      "warranty",
		"verdict":       "confirmed_diff",
		"note":          "should fail",
	})
	if response.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", response.Code, response.Body.String())
	}
	apiError := payload["error"].(map[string]any)
	if apiError["code"] != "mixed_versions" {
		t.Fatalf("unexpected error: %+v", apiError)
	}
}

func TestBootstrapAPIExposesLocalMockSource(t *testing.T) {
	client, _ := testHandler(t)
	response, payload := client.request(http.MethodGet, "/api/bootstrap", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.Code)
	}
	data := payload["data"].(map[string]any)
	if data["source"] != "local-mock" || data["activeSpecId"] != "spec-2026.11" {
		t.Fatalf("unexpected bootstrap: %+v", data)
	}
}

func TestEmbeddedComparisonPageIsServed(t *testing.T) {
	catalog, err := mockdata.Load(filepath.Join("..", "..", "mock", "catalog.json"))
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	persistence, err := store.New(t.TempDir(), catalog)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := New(service.New(persistence, catalog), http.FS(web.Content), logger)

	for _, test := range []struct {
		path    string
		contain string
	}{
		{"/", "规格对照台"},
		{"/app.js", "\"use strict\""},
		{"/styles.css", "--signal"},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d", test.path, response.Code)
		}
		if !strings.Contains(response.Body.String(), test.contain) {
			t.Fatalf("GET %s missing %q", test.path, test.contain)
		}
	}
}
