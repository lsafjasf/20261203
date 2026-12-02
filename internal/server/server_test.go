package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"configregression/internal/engine"
	"configregression/internal/fixture"
	"configregression/internal/mock"
	"configregression/internal/store"
)

func newTestServer(t *testing.T) (http.Handler, *store.Store) {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	localMock := mock.NewLocalMock(fixture.Profiles())
	eng := engine.New(localMock)
	return New(st, eng, localMock), st
}

func doJSON(t *testing.T, handler http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Buffer
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewBuffer(raw)
	} else {
		reader = bytes.NewBuffer(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var decoded map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("decode response: %v body=%s", err, rec.Body.String())
		}
	}
	return rec.Code, decoded
}

func TestHealthAndReportPage(t *testing.T) {
	handler, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("report page status = %d", rec.Code)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("配置回归报告")) {
		t.Fatalf("native HTML report not served")
	}

	status, body := doJSON(t, handler, http.MethodGet, "/api/health", nil)
	if status != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("health check failed: %d %v", status, body)
	}
}

func TestRunThenRollbackThenReuseRejected(t *testing.T) {
	handler, st := newTestServer(t)

	baseline := fixture.Baseline(fixture.ScenarioSearch, fixture.FullSampleCount)
	candidate := fixture.Candidate(baseline, "m-2026-12", "cand retrieval", "cand prompt")
	if _, err := st.SaveManifest(baseline); err != nil {
		t.Fatalf("save baseline: %v", err)
	}

	status, body := doJSON(t, handler, http.MethodPost, "/api/runs", map[string]any{
		"baselineScenarioId": fixture.ScenarioSearch,
		"candidateManifest":  candidate,
	})
	if status != http.StatusCreated {
		t.Fatalf("run status = %d body=%v", status, body)
	}
	if body["verdict"] != engine.VerdictPass {
		t.Fatalf("expected PASS, got %v", body["verdict"])
	}
	fingerprint, _ := body["candidateFingerprint"].(string)

	// Reuse is valid before any rollback.
	status, _ = doJSON(t, handler, http.MethodPost, "/api/reuse", map[string]any{
		"scenarioId":  fixture.ScenarioSearch,
		"fingerprint": fingerprint,
	})
	if status != http.StatusOK {
		t.Fatalf("reuse should be valid pre-rollback, status=%d", status)
	}

	status, pointBody := doJSON(t, handler, http.MethodPost, "/api/rollback-points", map[string]any{
		"scenarioId":        fixture.ScenarioSearch,
		"fingerprint":       fingerprint,
		"note":              "test point",
		"baselineEpoch":     0,
		"affectedScenarios": []string{fixture.ScenarioSearch},
	})
	if status != http.StatusCreated {
		t.Fatalf("rollback point status=%d body=%v", status, pointBody)
	}
	pointID, _ := pointBody["id"].(string)

	status, _ = doJSON(t, handler, http.MethodPost, "/api/rollback", map[string]any{
		"rollbackPointId": pointID,
	})
	if status != http.StatusOK {
		t.Fatalf("rollback failed status=%d", status)
	}

	// Stale results can no longer be reused after rollback.
	status, reuseBody := doJSON(t, handler, http.MethodPost, "/api/reuse", map[string]any{
		"scenarioId":  fixture.ScenarioSearch,
		"fingerprint": fingerprint,
	})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for stale reuse, got %d", status)
	}
	if _, ok := reuseBody["error"]; !ok {
		t.Fatalf("expected error explanation, got %v", reuseBody)
	}
}

func TestRunRejectsUnknownBaseline(t *testing.T) {
	handler, _ := newTestServer(t)
	candidate := fixture.Baseline("ghost", 10)
	status, body := doJSON(t, handler, http.MethodPost, "/api/runs", map[string]any{
		"baselineScenarioId": "ghost",
		"candidateManifest":  candidate,
	})
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing baseline, got %d (%v)", status, body)
	}
}
