package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"logcluster/internal/engine"
	"logcluster/internal/httpapi"
	"logcluster/internal/model"
)

func readJSON(t *testing.T, response *http.Response, target any) {
	t.Helper()
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("unexpected status %d: %s", response.StatusCode, body)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		t.Fatal(err)
	}
}

func TestAPIIngestQueryAndStaticPage(t *testing.T) {
	cluster, err := engine.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(httpapi.New(cluster))
	defer server.Close()

	body := `{"logs":[
		{"event_id":"http-1","timestamp":"2026-12-03T10:00:00Z","exception_type":"NetworkError","source":"gateway","message":"dial tcp timeout"},
		{"event_id":"http-2","timestamp":"2026-12-03T09:00:00Z","exception_type":"NetworkError","source":"gateway","message":"dial tcp timeout"}
	]}`
	request, err := http.NewRequest(http.MethodPost, server.URL+"/api/logs", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	var ingestResponse struct {
		Result model.IngestBatchResult `json:"result"`
	}
	readJSON(t, response, &ingestResponse)
	if ingestResponse.Result.Accepted != 2 {
		t.Fatalf("unexpected ingest response: %#v", ingestResponse)
	}
	groupID := ingestResponse.Result.Results[0].GroupID

	response, err = http.Get(server.URL + "/api/groups?exception_type=NetworkError")
	if err != nil {
		t.Fatal(err)
	}
	var groupResponse struct {
		Groups []model.Group `json:"groups"`
		Stats  model.Stats   `json:"stats"`
	}
	readJSON(t, response, &groupResponse)
	if len(groupResponse.Groups) != 1 || groupResponse.Groups[0].Count != 2 {
		t.Fatalf("unexpected groups response: %#v", groupResponse.Groups)
	}
	if groupResponse.Stats.Events != 2 {
		t.Fatalf("unexpected stats: %#v", groupResponse.Stats)
	}

	response, err = http.Get(server.URL + "/api/groups/" + groupID + "/events")
	if err != nil {
		t.Fatal(err)
	}
	var eventsResponse struct {
		Events []model.Event `json:"events"`
	}
	readJSON(t, response, &eventsResponse)
	if len(eventsResponse.Events) != 2 {
		t.Fatalf("expected two raw events, got %d", len(eventsResponse.Events))
	}

	response, err = http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	page, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !strings.Contains(string(page), "错误日志聚类") {
		t.Fatalf("native HTML page was not served: %d", response.StatusCode)
	}
}
