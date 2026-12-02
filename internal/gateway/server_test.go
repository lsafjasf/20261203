package gateway

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"modelgateway/internal/mockupstream"
	"modelgateway/internal/scenarios"
)

func newTestServer(t *testing.T) (*httptest.Server, *Store) {
	t.Helper()
	upstream := httptest.NewServer(mockupstream.New().Handler())
	t.Cleanup(upstream.Close)

	store, err := NewStore(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	client := NewClient(ClientConfig{BaseURL: upstream.URL, AttemptTimeout: 2 * time.Second})
	cfg := Config{
		MaxAttempts: 3, BaseBackoff: time.Millisecond, MaxBackoff: 5 * time.Millisecond,
		AttemptTimeout: 2 * time.Second, OverallTimeout: 10 * time.Second,
	}
	engine := NewEngine(client, store, cfg)
	server := httptest.NewServer(NewServer(engine, store).Handler())
	t.Cleanup(server.Close)
	return server, store
}

func invoke(t *testing.T, baseURL, scenario string) map[string]any {
	t.Helper()
	payload, _ := json.Marshal(map[string]string{
		"id": "req-" + scenario, "version": "v1", "scenario": scenario,
	})
	resp, err := http.Post(baseURL+"/v1/gateway/invoke", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %v", resp.StatusCode, body)
	}
	return body
}

func TestInvokeEndpointRecoveryFlow(t *testing.T) {
	server, _ := newTestServer(t)
	body := invoke(t, server.URL, scenarios.Recover)

	if body["final_category"] != "ok" {
		t.Fatalf("final_category = %v", body["final_category"])
	}
	if body["disposition"] != "retried_then_succeeded" {
		t.Fatalf("disposition = %v", body["disposition"])
	}
	if body["needs_manual"] != false {
		t.Fatalf("needs_manual = %v", body["needs_manual"])
	}
	record := body["record"].(map[string]any)
	chain := record["degradation_chain"].([]any)
	if len(chain) != 3 {
		t.Fatalf("chain length = %d", len(chain))
	}
}

func TestInvokeUnknownGoesManual(t *testing.T) {
	server, _ := newTestServer(t)
	body := invoke(t, server.URL, scenarios.Unknown)

	if body["final_category"] != "unknown" || body["needs_manual"] != true {
		t.Fatalf("unknown request not routed to manual: %v", body)
	}

	resp, err := http.Get(server.URL + "/v1/gateway/manual")
	if err != nil {
		t.Fatalf("manual: %v", err)
	}
	defer resp.Body.Close()
	var items []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&items)
	if len(items) != 1 || items[0]["request_id"] != "req-unknown" {
		t.Fatalf("manual queue = %v", items)
	}
}

func TestManualResolveEndpoint(t *testing.T) {
	server, _ := newTestServer(t)
	invoke(t, server.URL, scenarios.Parameter)

	payload, _ := json.Marshal(map[string]string{"note": "参数已修正"})
	req, _ := http.NewRequest(http.MethodPost,
		server.URL+"/v1/gateway/manual/req-parameter", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("resolve status = %d", resp.StatusCode)
	}
	var item map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&item)
	if item["resolved"] != true {
		t.Fatalf("item not resolved: %v", item)
	}
}

func TestScenarioCatalogEndpoint(t *testing.T) {
	server, _ := newTestServer(t)
	resp, err := http.Get(server.URL + "/v1/scenarios")
	if err != nil {
		t.Fatalf("scenarios: %v", err)
	}
	defer resp.Body.Close()
	var items []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&items)
	if len(items) != len(scenarios.Names()) {
		t.Fatalf("scenario count = %d", len(items))
	}
}

func TestRecordsEndpoints(t *testing.T) {
	server, _ := newTestServer(t)
	invoke(t, server.URL, scenarios.OK)

	resp, err := http.Get(server.URL + "/v1/gateway/records")
	if err != nil {
		t.Fatalf("records: %v", err)
	}
	defer resp.Body.Close()
	var items []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&items)
	if len(items) != 1 {
		t.Fatalf("records = %v", items)
	}

	detail, err := http.Get(server.URL + "/v1/gateway/records/req-ok")
	if err != nil {
		t.Fatalf("record detail: %v", err)
	}
	defer detail.Body.Close()
	var record map[string]any
	_ = json.NewDecoder(detail.Body).Decode(&record)
	if record["final_category"] != "ok" {
		t.Fatalf("detail = %v", record)
	}
}

func TestInvalidScenarioRejected(t *testing.T) {
	server, _ := newTestServer(t)
	payload, _ := json.Marshal(map[string]string{"scenario": "nope"})
	resp, err := http.Post(server.URL+"/v1/gateway/invoke", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
}

func TestNativeConsoleServed(t *testing.T) {
	server, _ := newTestServer(t)
	for _, path := range []string{"/", "/app.js", "/styles.css"} {
		resp, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatalf("get %s: %v", path, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s status = %d", path, resp.StatusCode)
		}
		_ = resp.Body.Close()
	}
}
