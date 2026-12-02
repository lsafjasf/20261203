package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"configservice/internal/service"
	"configservice/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *service.Service) {
	t.Helper()
	svc := service.New(mustStore(t))
	if err := svc.SeedIfEmpty(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	mux := http.NewServeMux()
	New(svc).Routes(mux, t.TempDir())
	return httptest.NewServer(mux), svc
}

func mustStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	return st
}

func TestUpdateAndImpactFlow(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/items")
	if err != nil {
		t.Fatalf("get items: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("items status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	body, _ := json.Marshal(map[string]string{"defaultValue": "off"})
	request, _ := http.NewRequest(http.MethodPut,
		server.URL+"/api/items/feature.flag", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	put, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if put.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d", put.StatusCode)
	}
	put.Body.Close()

	latest, err := http.Get(server.URL + "/api/impact/latest")
	if err != nil {
		t.Fatalf("latest: %v", err)
	}
	defer latest.Body.Close()
	if latest.StatusCode != http.StatusOK {
		t.Fatalf("latest status = %d", latest.StatusCode)
	}
	var report map[string]any
	if err := json.NewDecoder(latest.Body).Decode(&report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if report["highestRisk"] == "none" {
		t.Fatal("expected a non-none highest risk after a startup-critical change")
	}
}

func TestRollbackRoundTrip(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()

	post := func(path string, payload any) map[string]any {
		raw, _ := json.Marshal(payload)
		resp, err := http.Post(server.URL+path, "application/json", bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("post %s: %v", path, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			t.Fatalf("post %s status = %d", path, resp.StatusCode)
		}
		var out map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return out
	}

	putJSON(t, server, "/api/items/storage.backend", map[string]string{"currentValue": "s3"})
	plan := post("/api/rollbacks/prepare", map[string]any{
		"itemKey": "storage.backend", "targetVersion": 1,
	})
	if _, ok := plan["checks"]; !ok {
		t.Fatal("prepared plan must contain field checks")
	}
	result := post("/api/rollbacks/apply", plan)
	item, ok := result["item"].(map[string]any)
	if !ok || item["currentValue"] != "local" {
		t.Fatalf("rollback did not restore original value: %v", result)
	}
}

func putJSON(t *testing.T, server *httptest.Server, path string, payload any) {
	t.Helper()
	raw, _ := json.Marshal(payload)
	request, _ := http.NewRequest(http.MethodPut, server.URL+path, bytes.NewReader(raw))
	request.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("put %s: %v", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		t.Fatalf("put %s status = %d", path, resp.StatusCode)
	}
}
