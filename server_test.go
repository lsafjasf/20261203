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

func TestServerRoutesAndProtection(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	server := NewServer(store, "test-data")
	testServer := httptest.NewServer(server.Routes())
	defer testServer.Close()
	client := testServer.Client()

	healthResponse, err := client.Get(testServer.URL + "/api/health")
	if err != nil {
		t.Fatalf("health request: %v", err)
	}
	defer healthResponse.Body.Close()
	var health map[string]any
	if err := json.NewDecoder(healthResponse.Body).Decode(&health); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if health["status"] != "ok" || health["engine_version"] != EngineVersion {
		t.Fatalf("unexpected health: %#v", health)
	}

	chainResponse, err := client.Get(testServer.URL + "/api/chain/MOCK-ALIGNED-006")
	if err != nil {
		t.Fatalf("chain request: %v", err)
	}
	var chainPayload struct {
		Evaluation Evaluation `json:"evaluation"`
	}
	if err := json.NewDecoder(chainResponse.Body).Decode(&chainPayload); err != nil {
		chainResponse.Body.Close()
		t.Fatalf("decode chain: %v", err)
	}
	chainResponse.Body.Close()
	if chainPayload.Evaluation.Decision != DecisionAllow {
		t.Fatalf("aligned sample decision = %s, want allow", chainPayload.Evaluation.Decision)
	}

	deletePlatform, err := http.NewRequest(http.MethodDelete, testServer.URL+"/api/admin/rules/PLT-BASE-001", nil)
	if err != nil {
		t.Fatal(err)
	}
	platformResponse, err := client.Do(deletePlatform)
	if err != nil {
		t.Fatalf("delete platform request: %v", err)
	}
	var protectedError struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(platformResponse.Body).Decode(&protectedError); err != nil {
		platformResponse.Body.Close()
		t.Fatalf("decode protected error: %v", err)
	}
	platformResponse.Body.Close()
	if platformResponse.StatusCode != http.StatusForbidden || protectedError.Error.Code != "BASELINE_RULE_DELETE_FORBIDDEN" {
		t.Fatalf("platform delete status=%d code=%s", platformResponse.StatusCode, protectedError.Error.Code)
	}

	deleteTenant, err := http.NewRequest(http.MethodDelete, testServer.URL+"/api/admin/rules/TN-ACME-PUB-001", nil)
	if err != nil {
		t.Fatal(err)
	}
	tenantResponse, err := client.Do(deleteTenant)
	if err != nil {
		t.Fatalf("delete tenant request: %v", err)
	}
	tenantResponse.Body.Close()
	if tenantResponse.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated tenant delete status = %d, want 401", tenantResponse.StatusCode)
	}

	toggleBody := bytes.NewBufferString(`{"enabled":false,"reason":"HTTP test toggle","actor":"http-test"}`)
	toggleRequest, err := http.NewRequest(http.MethodPost, testServer.URL+"/api/admin/rules/TN-ACME-PUB-001/toggle", toggleBody)
	if err != nil {
		t.Fatal(err)
	}
	toggleRequest.Header.Set("Content-Type", "application/json")
	toggleRequest.Header.Set("X-Admin-Role", "admin")
	toggleResponse, err := client.Do(toggleRequest)
	if err != nil {
		t.Fatalf("toggle request: %v", err)
	}
	var togglePayload struct {
		Rule          Rule          `json:"rule"`
		VersionRecord VersionRecord `json:"version_record"`
	}
	if err := json.NewDecoder(toggleResponse.Body).Decode(&togglePayload); err != nil {
		toggleResponse.Body.Close()
		t.Fatalf("decode toggle: %v", err)
	}
	toggleResponse.Body.Close()
	if toggleResponse.StatusCode != http.StatusOK || togglePayload.Rule.Enabled {
		t.Fatalf("toggle status=%d enabled=%v", toggleResponse.StatusCode, togglePayload.Rule.Enabled)
	}
	if togglePayload.VersionRecord.Action != "update" {
		t.Fatalf("version action = %s, want update", togglePayload.VersionRecord.Action)
	}

	indexResponse, err := client.Get(testServer.URL + "/")
	if err != nil {
		t.Fatalf("index request: %v", err)
	}
	indexBody, _ := io.ReadAll(indexResponse.Body)
	indexResponse.Body.Close()
	if indexResponse.StatusCode != http.StatusOK || !strings.Contains(string(indexBody), "规则冲突覆盖链控制台") {
		t.Fatalf("index page status=%d contains-title=%v", indexResponse.StatusCode, strings.Contains(string(indexBody), "规则冲突覆盖链控制台"))
	}

	scriptResponse, err := client.Get(testServer.URL + "/static/app.js")
	if err != nil {
		t.Fatalf("static script request: %v", err)
	}
	scriptBody, _ := io.ReadAll(scriptResponse.Body)
	scriptResponse.Body.Close()
	if scriptResponse.StatusCode != http.StatusOK || !strings.Contains(string(scriptBody), "renderChain") {
		t.Fatalf("app.js status=%d bytes=%d", scriptResponse.StatusCode, len(scriptBody))
	}
}

func TestEvaluateCustomRequest(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	testServer := httptest.NewServer(NewServer(store, "test-data").Routes())
	defer testServer.Close()

	body := bytes.NewBufferString(`{"request":{"action":"refund","tenant_id":"acme","user_role":"support_lead","context":{"amount":4200,"amount_over_1000":true,"has_idempotency_key":true,"audit_recorded":true,"requirement_status":{"finance_approval":false}}}}`)
	response, err := http.Post(testServer.URL+"/api/evaluate", "application/json", body)
	if err != nil {
		t.Fatalf("evaluate request: %v", err)
	}
	defer response.Body.Close()
	var payload struct {
		Evaluation Evaluation `json:"evaluation"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatalf("decode evaluation: %v", err)
	}
	if response.StatusCode != http.StatusOK || payload.Evaluation.Decision != DecisionRequire || payload.Evaluation.PrimaryRuleID != "WF-REFUND-003" {
		t.Fatalf("unexpected evaluation status=%d decision=%s primary=%s", response.StatusCode, payload.Evaluation.Decision, payload.Evaluation.PrimaryRuleID)
	}
}
