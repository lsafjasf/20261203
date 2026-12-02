package webapp

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"rulecraft/internal/rules"
	"rulecraft/internal/store"
)

func newTestAPI(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	ruleStore, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	mux := http.NewServeMux()
	New(ruleStore).Register(mux)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server, ruleStore
}

func postJSON(t *testing.T, url string, body any, wantStatus int, destination any) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	response, err := http.Post(url, "application/json", bytes.NewReader(data))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer response.Body.Close()
	if response.StatusCode != wantStatus {
		payload, _ := io.ReadAll(response.Body)
		t.Fatalf("status = %d, want %d: %s", response.StatusCode, wantStatus, payload)
	}
	if destination != nil {
		if err := json.NewDecoder(response.Body).Decode(destination); err != nil {
			t.Fatalf("decode response: %v", err)
		}
	}
}

func getJSON(t *testing.T, url string, destination any) {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(response.Body)
		t.Fatalf("status = %d: %s", response.StatusCode, payload)
	}
	if err := json.NewDecoder(response.Body).Decode(destination); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

func TestParseAnalyzeAndPreviewAPI(t *testing.T) {
	server, _ := newTestAPI(t)
	var parsed rules.ParseResult
	postJSON(t, server.URL+"/api/rules/parse", map[string]string{
		"text": "当订单金额超过 1000 元且客户等级为 VIP 时，通知客服主管优先跟进",
	}, http.StatusOK, &parsed)
	if parsed.Rule.Trigger.Event != "order.created" || len(parsed.Rule.Trigger.Conditions) != 2 {
		t.Fatalf("parsed rule = %#v", parsed.Rule)
	}

	var analysis rules.Analysis
	postJSON(t, server.URL+"/api/rules/analyze", map[string]any{"rule": parsed.Rule}, http.StatusOK, &analysis)
	if !analysis.CanEnable {
		t.Fatalf("duplicate notification should be a warning: %#v", analysis)
	}
	if len(analysis.Conflicts) != 1 || analysis.Conflicts[0].Code != "rule.duplicate" {
		t.Fatalf("conflicts = %#v, want duplicate warning", analysis.Conflicts)
	}

	var preview rules.PreviewResponse
	postJSON(t, server.URL+"/api/rules/preview", map[string]any{
		"rule": parsed.Rule, "eventIds": []string{"EVT-1001", "EVT-1002"},
	}, http.StatusOK, &preview)
	if preview.MatchedCount != 1 || preview.Source != "local-mock" {
		t.Fatalf("preview = %#v", preview)
	}
	var archive struct {
		Counts map[string]any `json:"counts"`
	}
	getJSON(t, server.URL+"/api/archive", &archive)
	if hits, ok := archive.Counts["hits"].(float64); !ok || hits != 1 {
		t.Fatalf("archived hits = %#v, want 1", archive.Counts["hits"])
	}
}

func TestSaveBlocksConflictAndArchivesVersion(t *testing.T) {
	server, ruleStore := newTestAPI(t)
	conflict := rules.Rule{
		ID: "conflict-rule", Name: "冲突规则", Description: "当订单金额超过 1200 元且客户等级为 VIP 时，分配给财务组",
		Priority: 80,
		Trigger: rules.Trigger{Event: "order.created", Conditions: []rules.Condition{
			{Field: "amount", Label: "订单金额", Operator: "gt", Value: "1200", Unit: "元"},
			{Field: "customer_tier", Label: "客户等级", Operator: "eq", Value: "VIP"},
		}},
		Action: rules.Action{Type: "assign", Target: "财务组"},
	}
	var errorBody struct {
		Error    string         `json:"error"`
		Analysis rules.Analysis `json:"analysis"`
	}
	postJSON(t, server.URL+"/api/rules/save", map[string]any{
		"rule": conflict, "activate": true,
	}, http.StatusConflict, &errorBody)
	if errorBody.Analysis.CanEnable {
		t.Fatal("conflict response should contain a blocking analysis")
	}
	if len(ruleStore.Versions("conflict-rule")) != 0 {
		t.Fatal("conflicting rule must not create a version")
	}

	safe := conflict
	safe.ID = "safe-rule"
	safe.Name = "安全规则"
	safe.Description = "当订单金额低于 500 元且区域为西北时，通知区域经理"
	safe.Trigger.Conditions = []rules.Condition{
		{Field: "amount", Label: "订单金额", Operator: "lt", Value: "500", Unit: "元"},
		{Field: "region", Label: "区域", Operator: "eq", Value: "西北"},
	}
	safe.Action = rules.Action{Type: "notify", Target: "区域经理"}
	var saved struct {
		Rule rules.Rule `json:"rule"`
	}
	postJSON(t, server.URL+"/api/rules/save", map[string]any{
		"rule": safe, "activate": true,
	}, http.StatusOK, &saved)
	if saved.Rule.Version != 1 || saved.Rule.Status != rules.StatusEnabled {
		t.Fatalf("saved rule = %#v, want enabled v1", saved.Rule)
	}
	var versions struct {
		Versions []rules.VersionRecord `json:"versions"`
	}
	getJSON(t, server.URL+"/api/rules/safe-rule/versions", &versions)
	if len(versions.Versions) != 1 || versions.Versions[0].Rule.ID != "safe-rule" {
		t.Fatalf("versions = %#v", versions.Versions)
	}
}

func TestMockEndpoints(t *testing.T) {
	server, _ := newTestAPI(t)
	var events struct {
		Source string        `json:"source"`
		Events []rules.Event `json:"events"`
	}
	getJSON(t, server.URL+"/api/mock/events", &events)
	if events.Source != "local-mock" || len(events.Events) != 8 {
		t.Fatalf("mock events = %#v", events)
	}

	candidate := rules.Rule{
		ID: "mock-rule", Name: "mock", Priority: 70,
		Trigger: rules.Trigger{Event: "ticket.no_response", Conditions: []rules.Condition{
			{Field: "waiting_hours", Label: "未响应时长", Operator: "gte", Value: "24", Unit: "小时"},
		}},
		Action: rules.Action{Type: "assign", Target: "售后组"},
	}
	var priorityResponse map[string]any
	postJSON(t, server.URL+"/api/mock/priority", map[string]any{
		"rule": candidate, "eventId": "EVT-3001",
	}, http.StatusOK, &priorityResponse)
	if priorityResponse["source"] != "local-mock" {
		t.Fatalf("mock priority source = %#v", priorityResponse["source"])
	}
}
