package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestApp(t *testing.T, seed bool, policyPath string) (*Store, *httptest.Server) {
	t.Helper()
	t.Setenv("MASK_HASH_KEY", "server-test-hash-key")
	t.Setenv("MASK_POLICY_FILE", policyPath)
	if seed {
		t.Setenv("SEED_DEMO", "true")
	} else {
		t.Setenv("SEED_DEMO", "false")
	}
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	app := NewServer(store)
	server := httptest.NewServer(app.Handler())
	t.Cleanup(server.Close)
	return store, server
}

func loginTestClient(t *testing.T, baseURL, username, password string) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar: %v", err)
	}
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	status, body := requestJSON(t, client, http.MethodPost, baseURL+"/api/login", map[string]any{
		"username": username,
		"password": password,
	})
	if status != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", status, body)
	}
	return client
}

func requestJSON(t *testing.T, client *http.Client, method, url string, payload any) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("request %s %s: %v", method, url, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return response.StatusCode, body
}

func writeBadPolicy(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mask-policy.json")
	content := []byte(`{"extra_rules":[{"name":"broken","kind":"api_key","pattern":"["}]}`)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write bad policy: %v", err)
	}
	return path
}

func incomingTrace() map[string]any {
	now := time.Now().UTC()
	return map[string]any{
		"id":          "trc_ingest_test",
		"name":        "ingest test",
		"status":      "failed",
		"started_at":  now,
		"duration_ms": 240,
		"model":       "gpt-test",
		"environment": "test",
		"spans": []any{
			map[string]any{
				"id":          "spn_ingest_1",
				"name":        "tool.lookup",
				"kind":        "tool",
				"status":      "failed",
				"started_at":  now,
				"duration_ms": 240,
				"prompt":      "客户：林雨，邮箱 lin.yu@example.com，密钥 sk-test1234567890abcdef。",
				"error":       "tool credential expired",
				"tool": map[string]any{
					"name": "crm.lookup",
					"arguments": map[string]any{
						"authorization": "Bearer tool-secret-1234567890",
						"email":         "lin.yu@example.com",
					},
				},
			},
		},
	}
}

func TestIngestStopsWhenMaskingConfigurationIsBroken(t *testing.T) {
	store, server := newTestApp(t, false, writeBadPolicy(t))
	client := loginTestClient(t, server.URL, "admin", "admin123")

	status, body := requestJSON(t, client, http.MethodPost, server.URL+"/api/traces", incomingTrace())
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("ingest status = %d, body = %s", status, body)
	}
	var failure apiError
	if err := json.Unmarshal(body, &failure); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if failure.Error != "masking_configuration_error" {
		t.Fatalf("error code = %q", failure.Error)
	}
	if store.Stats().TraceCount != 0 {
		t.Fatalf("trace was written despite masking failure: %+v", store.Stats())
	}
	for _, path := range []string{store.failedSpansFile, store.correlationsFile} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected persisted file %s (err=%v)", path, err)
		}
	}
}

func TestIngestMasksPersistsAndValidates(t *testing.T) {
	store, server := newTestApp(t, false, "")
	client := loginTestClient(t, server.URL, "admin", "admin123")

	status, body := requestJSON(t, client, http.MethodPost, server.URL+"/api/traces", incomingTrace())
	if status != http.StatusCreated {
		t.Fatalf("ingest status = %d, body = %s", status, body)
	}
	if strings.Contains(string(body), "lin.yu@example.com") || strings.Contains(string(body), "sk-test") {
		t.Fatalf("ingest response leaked raw data: %s", body)
	}
	if store.Stats().TraceCount != 1 {
		t.Fatalf("trace count = %d", store.Stats().TraceCount)
	}

	status, body = requestJSON(t, client, http.MethodGet, server.URL+"/api/traces/trc_ingest_test", nil)
	if status != http.StatusOK {
		t.Fatalf("detail status = %d, body = %s", status, body)
	}
	for _, raw := range []string{"lin.yu@example.com", "sk-test1234567890abcdef", "tool-secret-1234567890", "林雨"} {
		if strings.Contains(string(body), raw) {
			t.Fatalf("detail response leaked %q: %s", raw, body)
		}
	}
	if !strings.Contains(string(body), "[REDACTED:") {
		t.Fatalf("detail response has no redaction token: %s", body)
	}

	failedData, err := os.ReadFile(store.failedSpansFile)
	if err != nil {
		t.Fatalf("read failed spans: %v", err)
	}
	correlationData, err := os.ReadFile(store.correlationsFile)
	if err != nil {
		t.Fatalf("read correlations: %v", err)
	}
	for _, data := range [][]byte{failedData, correlationData} {
		for _, raw := range []string{"lin.yu@example.com", "sk-test1234567890abcdef", "tool-secret-1234567890", "林雨"} {
			if strings.Contains(string(data), raw) {
				t.Fatalf("JSON persistence leaked %q", raw)
			}
		}
	}
	var failed []FailedSpanRecord
	if err := json.Unmarshal(failedData, &failed); err != nil {
		t.Fatalf("decode failed spans: %v", err)
	}
	if len(failed) != 1 || failed[0].SpanID != "spn_ingest_1" {
		t.Fatalf("failed span persistence = %#v", failed)
	}

	status, body = requestJSON(t, client, http.MethodPost, server.URL+"/api/mock/validate", map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("validation status = %d, body = %s", status, body)
	}
	var validation validationResponse
	if err := json.Unmarshal(body, &validation); err != nil {
		t.Fatalf("decode validation: %v", err)
	}
	if !validation.Passed || len(validation.Findings) != 0 {
		t.Fatalf("validation failed: %+v", validation)
	}

	status, body = requestJSON(t, client, http.MethodPost, server.URL+"/api/mock/anomaly", map[string]any{
		"trace_id": "trc_ingest_test",
	})
	if status != http.StatusOK {
		t.Fatalf("anomaly status = %d, body = %s", status, body)
	}
	if !strings.Contains(string(body), `"source":"local-mock"`) {
		t.Fatalf("anomaly response is not marked local mock: %s", body)
	}
}

func TestInvestigatorOnlyReceivesAuthorizedFields(t *testing.T) {
	_, server := newTestApp(t, true, "")
	admin := loginTestClient(t, server.URL, "admin", "admin123")
	fields := []string{"trace.name", "trace.status", "span.status", "span.prompt"}
	status, body := requestJSON(t, admin, http.MethodPut, server.URL+"/api/admin/access", map[string]any{
		"investigator_fields": fields,
	})
	if status != http.StatusOK {
		t.Fatalf("update access status = %d, body = %s", status, body)
	}

	investigator := loginTestClient(t, server.URL, "investigator", "investigator123")
	status, body = requestJSON(t, investigator, http.MethodGet, server.URL+"/api/traces/trc_9f2a71c4d8", nil)
	if status != http.StatusOK {
		t.Fatalf("investigator detail status = %d, body = %s", status, body)
	}
	var detail struct {
		Trace map[string]any `json:"trace"`
	}
	if err := json.Unmarshal(body, &detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if detail.Trace["name"] == nil {
		t.Fatal("authorized trace.name is missing")
	}
	for _, forbidden := range []string{"model", "duration_ms", "environment"} {
		if _, exists := detail.Trace[forbidden]; exists {
			t.Fatalf("unauthorized trace field %q leaked", forbidden)
		}
	}
	spans, ok := detail.Trace["spans"].([]any)
	if !ok || len(spans) == 0 {
		t.Fatalf("spans missing: %#v", detail.Trace["spans"])
	}
	first := spans[0].(map[string]any)
	if first["prompt"] == nil || first["status"] == nil {
		t.Fatalf("authorized span fields missing: %#v", first)
	}
	for _, forbidden := range []string{"output", "error", "tool", "attributes", "tokens"} {
		if _, exists := first[forbidden]; exists {
			t.Fatalf("unauthorized span field %q leaked", forbidden)
		}
	}

	status, _ = requestJSON(t, investigator, http.MethodGet, server.URL+"/api/admin/access", nil)
	if status != http.StatusForbidden {
		t.Fatalf("investigator admin access status = %d, want 403", status)
	}
}
