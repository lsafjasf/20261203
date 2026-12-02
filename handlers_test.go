package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPRoutesAndStaticChecklistPage(t *testing.T) {
	service, _ := newTestService(t)
	server := httptest.NewServer(NewHandler(service).Routes())
	defer server.Close()

	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), "事故响应指挥台") {
		t.Fatalf("checklist page not served: status=%d body=%q", response.StatusCode, body)
	}
	if got := response.Header.Get("Content-Security-Policy"); !strings.Contains(got, "default-src 'self'") {
		t.Fatalf("missing restrictive CSP: %q", got)
	}

	createBody := bytes.NewBufferString(`{"title":"HTTP 端到端事故","severity":"SEV2"}`)
	createResponse, err := http.Post(server.URL+"/api/incidents", "application/json", createBody)
	if err != nil {
		t.Fatal(err)
	}
	defer createResponse.Body.Close()
	if createResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create incident status = %d", createResponse.StatusCode)
	}
	var incident Incident
	if err := json.NewDecoder(createResponse.Body).Decode(&incident); err != nil {
		t.Fatal(err)
	}
	if incident.Severity != SeveritySEV2 || len(incident.Tasks) != 8 {
		t.Fatalf("unexpected created incident: %+v", incident)
	}

	changeBody := bytes.NewBufferString(`{"severity":"SEV1"}`)
	request, err := http.NewRequest(http.MethodPatch, server.URL+"/api/incidents/"+incident.ID+"/severity", changeBody)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	changeResponse, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer changeResponse.Body.Close()
	if changeResponse.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(changeResponse.Body)
		t.Fatalf("change severity status = %d body=%s", changeResponse.StatusCode, body)
	}
	var recalculated RecalcResult
	if err := json.NewDecoder(changeResponse.Body).Decode(&recalculated); err != nil {
		t.Fatal(err)
	}
	if len(recalculated.Incident.Tasks) != 10 || len(recalculated.Added) != 2 {
		t.Fatalf("unexpected recalculation: tasks=%d added=%v", len(recalculated.Incident.Tasks), recalculated.Added)
	}
}
