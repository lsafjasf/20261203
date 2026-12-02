package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"errortexts/internal/store"
)

func setupServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	server := httptest.NewServer(NewServer(st))
	t.Cleanup(server.Close)
	return server, st
}

func TestEndToEndFlow(t *testing.T) {
	server, _ := setupServer(t)

	post := func(path string, body any) (int, map[string]any) {
		raw, _ := json.Marshal(body)
		res, err := http.Post(server.URL+path, "application/json", bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("post %s: %v", path, err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}

	if code, body := post("/api/processes", map[string]any{"id": "refund", "name": "退款流程"}); code != http.StatusCreated {
		t.Fatalf("create process status = %d body=%v", code, body)
	}
	if code, body := post("/api/error-codes", map[string]any{"code": "E1001", "name": "支付超时"}); code != http.StatusCreated {
		t.Fatalf("create error code status = %d body=%v", code, body)
	}

	entryInput := map[string]any{
		"errorCode": "E1001", "processId": "refund", "processVersion": 1,
		"locale": "en", "title": "Timeout", "message": "Payment timed out",
		"supportTicket": "SUP-7",
		"recovery":      []map[string]any{{"id": "r1", "label": "Retry"}},
	}
	code, body := post("/api/entries", entryInput)
	if code != http.StatusCreated {
		t.Fatalf("create entry status = %d body=%v", code, body)
	}
	entryID := body["id"].(string)

	// Same triple must be rejected as a conflict.
	if code, _ := post("/api/entries", entryInput); code != http.StatusConflict {
		t.Fatalf("duplicate entry status = %d, want 409", code)
	}

	// Publish, then resolve via a locale that needs fallback within v1.
	res, err := http.Post(server.URL+"/api/entries/"+entryID+"/publish", "application/json", nil)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("publish failed: %v status=%d", err, res.StatusCode)
	}
	res.Body.Close()

	res, err = http.Get(server.URL + "/api/resolve?errorCode=E1001&processId=refund&processVersion=1&locale=zh-CN")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	var resolved map[string]any
	_ = json.NewDecoder(res.Body).Decode(&resolved)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || resolved["resolvedLocale"] != "en" {
		t.Fatalf("resolve v1 = %d %v", res.StatusCode, resolved)
	}

	// Process update creates v2 and pushes the entry into the review queue.
	code, _ = post("/api/processes/refund/versions", map[string]any{"reason": "流程改造"})
	if code != http.StatusCreated {
		t.Fatalf("process update status = %d", code)
	}
	res, err = http.Get(server.URL + "/api/resolve?errorCode=E1001&processId=refund&processVersion=2&locale=zh-CN")
	if err != nil {
		t.Fatalf("resolve v2: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("cross-version fallback status = %d, want 409", res.StatusCode)
	}

	// Candidates come from the local deterministic mock.
	res, err = http.Get(server.URL + "/api/entries/" + entryID + "/candidates")
	if err != nil {
		t.Fatalf("candidates: %v", err)
	}
	var candidates []map[string]any
	_ = json.NewDecoder(res.Body).Decode(&candidates)
	res.Body.Close()
	if len(candidates) != 3 {
		t.Fatalf("candidate count = %d, want 3", len(candidates))
	}

	// The native HTML editor is served from the embedded assets.
	res, err = http.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("index: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("index status = %d", res.StatusCode)
	}
}
