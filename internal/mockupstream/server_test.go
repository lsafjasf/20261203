package mockupstream

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"modelgateway/internal/scenarios"
)

func post(t *testing.T, handler http.Handler, scenario, requestID string) *httptest.ResponseRecorder {
	t.Helper()
	body := bytes.NewBufferString(`{"id":"` + requestID + `","version":"v1","scenario":"` + scenario + `"}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/models/generate", body)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestScenarioStatusCodes(t *testing.T) {
	handler := New().Handler()
	cases := []struct {
		scenario   string
		wantStatus int
	}{
		{scenarios.OK, http.StatusOK},
		{scenarios.Parameter, http.StatusBadRequest},
		{scenarios.RateLimit, http.StatusTooManyRequests},
		{scenarios.ThrottledUpstream, http.StatusServiceUnavailable},
		{scenarios.Timeout, http.StatusGatewayTimeout},
		{scenarios.Security, http.StatusForbidden},
		{scenarios.Upstream, http.StatusServiceUnavailable},
		{scenarios.Structure, http.StatusOK},
		{scenarios.StaleVersion, http.StatusOK},
		{scenarios.Unknown, http.StatusTeapot},
	}
	for _, tc := range cases {
		t.Run(tc.scenario, func(t *testing.T) {
			rec := post(t, handler, tc.scenario, "req-"+tc.scenario)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
		})
	}
}

func TestRateLimitCarriesRetryAfter(t *testing.T) {
	rec := post(t, New().Handler(), scenarios.RateLimit, "req-rl")
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("rate limit sample must carry Retry-After")
	}
}

func TestStructureSampleIsMalformedJSON(t *testing.T) {
	rec := post(t, New().Handler(), scenarios.Structure, "req-struct")
	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err == nil {
		t.Fatalf("structure sample must be malformed JSON, got %s", rec.Body.String())
	}
}

func TestStaleVersionUsesLegacyIdentity(t *testing.T) {
	rec := post(t, New().Handler(), scenarios.StaleVersion, "req-stale")
	if !strings.Contains(rec.Body.String(), "stale-legacy-id") ||
		!strings.Contains(rec.Body.String(), "v0.9-legacy") {
		t.Fatalf("stale sample did not echo legacy identity: %s", rec.Body.String())
	}
}

func TestRecoverScenarioFailsThenSucceeds(t *testing.T) {
	server := New()
	handler := server.Handler()

	first := post(t, handler, scenarios.Recover, "req-recover")
	second := post(t, handler, scenarios.Recover, "req-recover")
	third := post(t, handler, scenarios.Recover, "req-recover")

	if first.Code != http.StatusServiceUnavailable || second.Code != http.StatusServiceUnavailable {
		t.Fatalf("first two attempts must be 503, got %d/%d", first.Code, second.Code)
	}
	if third.Code != http.StatusOK {
		t.Fatalf("third attempt must recover to 200, got %d", third.Code)
	}

	var envelope struct {
		RequestID string `json:"request_id"`
		Version   string `json:"version"`
		OK        bool   `json:"ok"`
	}
	if err := json.Unmarshal(third.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("recovered body not an envelope: %v", err)
	}
	if envelope.RequestID != "req-recover" || envelope.Version != "v1" || !envelope.OK {
		t.Fatalf("recovered envelope lost request binding: %+v", envelope)
	}
}

func TestRecoverStateIsKeyedPerRequest(t *testing.T) {
	handler := New().Handler()
	a1 := post(t, handler, scenarios.Recover, "req-a")
	b1 := post(t, handler, scenarios.Recover, "req-b")
	if a1.Code != http.StatusServiceUnavailable || b1.Code != http.StatusServiceUnavailable {
		t.Fatalf("each request must start its own recovery state, got %d/%d", a1.Code, b1.Code)
	}
}

func TestTLSMarker(t *testing.T) {
	rec := post(t, New().Handler(), scenarios.TLSError, "req-tls")
	if rec.Header().Get("Content-Type") != "application/x-mock-transport" {
		t.Fatalf("unexpected content type %q", rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), "tls:") {
		t.Fatalf("tls marker missing: %s", rec.Body.String())
	}
}

func TestBadJSONRejected(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/models/generate",
		strings.NewReader("{not json"))
	rec := httptest.NewRecorder()
	New().Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}
