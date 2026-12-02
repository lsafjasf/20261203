package refactor

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPExecutionAndResumeFlow(t *testing.T) {
	store, updater, mock, plan, executor := newTestPlan(t)
	handler := NewServer(store, executor, updater, mock, nil).Handler()
	server := httptest.NewServer(handler)
	defer server.Close()

	response, err := http.Get(server.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", response.StatusCode)
	}

	response = postJSON(t, server.URL+"/api/plans/"+plan.ID+"/execute", map[string]string{
		"failAtStepId": "step-verify-callers",
	})
	var failed ExecutionResult
	decodeJSON(t, response, &failed)
	if response.StatusCode != http.StatusOK || failed.Status != StatusFailed {
		t.Fatalf("execute response = %d %+v", response.StatusCode, failed)
	}

	response, err = http.Get(server.URL + "/api/plans/" + plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	var state StateResponse
	decodeJSON(t, response, &state)
	if !state.Safety.OK || state.Plan.Status != StatusFailed {
		t.Fatalf("unexpected state after failure: safety=%v status=%s", state.Safety.OK, state.Plan.Status)
	}
	if state.Plan.Steps[3].LastCheckpointID != failed.RollbackPointID {
		t.Errorf("step checkpoint = %s, want %s", state.Plan.Steps[3].LastCheckpointID, failed.RollbackPointID)
	}

	response = postJSON(t, server.URL+"/api/plans/"+plan.ID+"/resume", map[string]string{})
	var resumed ExecutionResult
	decodeJSON(t, response, &resumed)
	if response.StatusCode != http.StatusOK || resumed.Status != StatusCompleted {
		t.Fatalf("resume response = %d %+v", response.StatusCode, resumed)
	}
	if len(resumed.ConfirmedReused) != 3 {
		t.Fatalf("confirmed reused = %v, want three steps", resumed.ConfirmedReused)
	}
}

func postJSON(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func decodeJSON(t *testing.T, response *http.Response, target any) {
	t.Helper()
	defer response.Body.Close()
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		t.Fatal(err)
	}
}
