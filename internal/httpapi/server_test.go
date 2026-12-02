package httpapi_test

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

	"example.com/codexplain/internal/httpapi"
	"example.com/codexplain/internal/service"
)

func testServer(t *testing.T) (*httptest.Server, *service.Service) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/ui\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	source := `package ui

func Handle(name string) string {
	if name == "" {
		return "anonymous"
	}
	return name
}
`
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	svc, err := service.Open(root, filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("open service: %v", err)
	}
	server := httptest.NewServer(httpapi.New(svc, nil).Handler())
	t.Cleanup(server.Close)
	return server, svc
}

func request(t *testing.T, method, url string, body any) (int, []byte, string) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, data, resp.Header.Get("Content-Type")
}

func TestNativePageAndJSONAPI(t *testing.T) {
	server, svc := testServer(t)

	status, page, contentType := request(t, http.MethodGet, server.URL+"/", nil)
	if status != http.StatusOK || !strings.Contains(contentType, "text/html") {
		t.Fatalf("index status=%d type=%s", status, contentType)
	}
	if !strings.Contains(string(page), "Codexplain") || !strings.Contains(string(page), "/app.js") {
		t.Fatal("native HTML page is missing expected markup")
	}
	if strings.Contains(string(page), "react") || strings.Contains(string(page), "vue") {
		t.Fatal("page should not depend on a frontend framework")
	}

	status, js, contentType := request(t, http.MethodGet, server.URL+"/app.js", nil)
	if status != http.StatusOK || !strings.Contains(contentType, "javascript") {
		t.Fatalf("app.js status=%d type=%s", status, contentType)
	}
	if !strings.Contains(string(js), "fetch(") {
		t.Fatal("app.js should use native fetch")
	}

	status, dashboardBody, contentType := request(t, http.MethodGet, server.URL+"/api/dashboard", nil)
	if status != http.StatusOK || !strings.Contains(contentType, "application/json") {
		t.Fatalf("dashboard status=%d type=%s", status, contentType)
	}
	var dashboard service.Dashboard
	if err := json.Unmarshal(dashboardBody, &dashboard); err != nil {
		t.Fatalf("dashboard decode: %v", err)
	}
	if len(dashboard.Symbols) != 1 || dashboard.Symbols[0].Symbol.Name != "Handle" {
		t.Fatalf("unexpected dashboard symbols: %+v", dashboard.Symbols)
	}
	symbolID := dashboard.Symbols[0].Symbol.ID

	status, explainBody, _ := request(t, http.MethodPost,
		server.URL+"/api/symbols/"+symbolID+"/explain", map[string]any{"force": false})
	if status != http.StatusOK {
		t.Fatalf("explain status=%d body=%s", status, explainBody)
	}
	var explained map[string]any
	if err := json.Unmarshal(explainBody, &explained); err != nil {
		t.Fatal(err)
	}
	if explained["cacheHit"] != false {
		t.Fatal("first generation must miss cache")
	}

	status, noteBody, _ := request(t, http.MethodPost,
		server.URL+"/api/symbols/"+symbolID+"/notes", map[string]any{"text": "保留人工说明"})
	if status != http.StatusCreated {
		t.Fatalf("note status=%d body=%s", status, noteBody)
	}

	status, stateBody, _ := request(t, http.MethodGet, server.URL+"/api/state", nil)
	if status != http.StatusOK {
		t.Fatalf("state status=%d", status)
	}
	var raw map[string]any
	if err := json.Unmarshal(stateBody, &raw); err != nil {
		t.Fatal(err)
	}
	explanations, ok := raw["explanations"].(map[string]any)
	if !ok || explanations[symbolID] == nil {
		t.Fatal("state JSON does not contain explanation records")
	}
	if len(svc.StateJSON().Events) == 0 {
		t.Fatal("state JSON should retain audit events")
	}
}
