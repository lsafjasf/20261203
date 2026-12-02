package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func newTestServer(t *testing.T, delay time.Duration) (*httptest.Server, *App, *Store, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	app := NewApp(store)
	app.executionDelay = delay
	server := httptest.NewServer(newHandler(app))
	t.Cleanup(server.Close)
	return server, app, store, dir
}

func postJSON(t *testing.T, url string, input, output any) int {
	t.Helper()
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	response, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer response.Body.Close()
	if output != nil {
		if err := json.NewDecoder(response.Body).Decode(output); err != nil {
			t.Fatalf("decode response from %s: %v", url, err)
		}
	}
	return response.StatusCode
}

func getJSON(t *testing.T, url string, output any) int {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer response.Body.Close()
	if output != nil {
		if err := json.NewDecoder(response.Body).Decode(output); err != nil {
			t.Fatalf("decode response from %s: %v", url, err)
		}
	}
	return response.StatusCode
}

func waitTask(t *testing.T, baseURL, taskID string) ExecutionTask {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var task ExecutionTask
		if code := getJSON(t, baseURL+"/api/executions/"+taskID, &task); code != http.StatusOK {
			t.Fatalf("task lookup returned %d", code)
		}
		if task.Status == "succeeded" || task.Status == "failed" {
			return task
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("task %s did not finish", taskID)
	return ExecutionTask{}
}

func interpret(t *testing.T, baseURL, query string) InterpretResponse {
	t.Helper()
	var result InterpretResponse
	if code := postJSON(t, baseURL+"/api/interpret", map[string]string{"query": query}, &result); code != http.StatusOK {
		t.Fatalf("interpret returned %d", code)
	}
	return result
}

func execute(t *testing.T, baseURL string, interpreted InterpretResponse) ConfirmResult {
	t.Helper()
	var result ConfirmResult
	body := ExecuteRequest{
		Title: interpreted.Title, Query: interpreted.Query, Tree: interpreted.Tree,
		PreviewToken: interpreted.PreviewToken,
	}
	if code := postJSON(t, baseURL+"/api/executions", body, &result); code != http.StatusCreated {
		t.Fatalf("execute returned %d", code)
	}
	task := waitTask(t, baseURL, result.Task.ID)
	if task.Status != "succeeded" {
		t.Fatalf("task failed: %s", task.Message)
	}
	return result
}

func TestPreviewRequiredAndSnapshotPersisted(t *testing.T) {
	server, _, _, dir := newTestServer(t, 8*time.Millisecond)
	interpreted := interpret(t, server.URL, "华东地区，员工超过 500 人，最近 30 天未活跃的重点客户")
	if len(interpreted.Tree.Children) != 4 {
		t.Fatalf("expected 4 conditions, got %d", len(interpreted.Tree.Children))
	}
	if interpreted.Estimate.Total != 32 || interpreted.Estimate.Matched == 0 {
		t.Fatalf("unexpected estimate: %+v", interpreted.Estimate)
	}
	if interpreted.PreviewToken == "" {
		t.Fatal("expected a preview token")
	}

	var rejected APIErrorEnvelope
	code := postJSON(t, server.URL+"/api/executions", ExecuteRequest{
		Title: interpreted.Title, Query: interpreted.Query, Tree: interpreted.Tree,
	}, &rejected)
	if code != http.StatusPreconditionRequired || rejected.Error.Code != "preview_required" {
		t.Fatalf("expected preview_required 428, got %d %+v", code, rejected)
	}

	result := execute(t, server.URL, interpreted)
	var detail FilterDetailResponse
	if code := getJSON(t, server.URL+"/api/filters/"+result.Filter.ID, &detail); code != http.StatusOK {
		t.Fatalf("filter detail returned %d", code)
	}
	if detail.Filter.SnapshotID == "" {
		t.Fatal("expected filter snapshot id")
	}
	if detail.Snapshot == nil || detail.Snapshot.MatchedCount != 2 {
		t.Fatalf("expected 2 matched records, got %+v", detail.Snapshot)
	}
	if len(detail.Records) != 2 {
		t.Fatalf("expected 2 result records, got %d", len(detail.Records))
	}

	for _, name := range []string{"filters.json", "snapshots.json"} {
		path := filepath.Join(dir, name)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if len(raw) < 20 {
			t.Fatalf("%s is unexpectedly small", name)
		}
	}
}

func TestConcurrentExecutionIsDeduplicated(t *testing.T) {
	server, app, store, _ := newTestServer(t, 90*time.Millisecond)
	_ = app
	interpreted := interpret(t, server.URL, "SaaS 行业，健康度超过 70")
	if !stateReadyForExecution(interpreted) {
		t.Fatalf("unexpected interpret issues: %+v", interpreted.Issues)
	}

	body, err := json.Marshal(ExecuteRequest{
		Title: interpreted.Title, Query: interpreted.Query, Tree: interpreted.Tree,
		PreviewToken: interpreted.PreviewToken,
	})
	if err != nil {
		t.Fatal(err)
	}

	const requests = 10
	results := make(chan ConfirmResult, requests)
	codes := make(chan int, requests)
	var wait sync.WaitGroup
	for i := 0; i < requests; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			response, err := http.Post(server.URL+"/api/executions", "application/json", bytes.NewReader(body))
			if err != nil {
				t.Errorf("concurrent POST: %v", err)
				return
			}
			defer response.Body.Close()
			codes <- response.StatusCode
			var result ConfirmResult
			if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
				t.Errorf("decode concurrent result: %v", err)
				return
			}
			results <- result
		}()
	}
	wait.Wait()
	close(results)
	close(codes)

	taskIDs := map[string]bool{}
	filterIDs := map[string]bool{}
	deduplicated := 0
	for result := range results {
		taskIDs[result.Task.ID] = true
		filterIDs[result.Filter.ID] = true
		if result.Deduplicated {
			deduplicated++
		}
	}
	for code := range codes {
		if code != http.StatusCreated && code != http.StatusOK {
			t.Fatalf("unexpected status code %d", code)
		}
	}
	if len(taskIDs) != 1 {
		t.Fatalf("expected one task, got %d: %v", len(taskIDs), taskIDs)
	}
	if len(filterIDs) != 1 {
		t.Fatalf("expected one saved filter, got %d", len(filterIDs))
	}
	if deduplicated != requests-1 {
		t.Fatalf("expected %d deduplicated responses, got %d", requests-1, deduplicated)
	}
	if len(store.ListFilters()) != 1 {
		t.Fatalf("expected one persisted filter, got %d", len(store.ListFilters()))
	}
	for taskID := range taskIDs {
		waitTask(t, server.URL, taskID)
	}
}

func TestExecutionFailsWhenSourceChangesDuringRun(t *testing.T) {
	server, _, _, _ := newTestServer(t, 90*time.Millisecond)
	interpreted := interpret(t, server.URL, "客户状态是重点客户")
	body, err := json.Marshal(ExecuteRequest{
		Title: interpreted.Title, Query: interpreted.Query, Tree: interpreted.Tree,
		PreviewToken: interpreted.PreviewToken,
	})
	if err != nil {
		t.Fatal(err)
	}
	var started ConfirmResult
	if code := postJSON(t, server.URL+"/api/executions", json.RawMessage(body), &started); code != http.StatusCreated {
		t.Fatalf("execute returned %d", code)
	}
	time.Sleep(25 * time.Millisecond)
	var mutation DemoMutationResponse
	if code := postJSON(t, server.URL+"/api/demo/source-update", map[string]string{"field": "status"}, &mutation); code != http.StatusOK {
		t.Fatalf("source update returned %d", code)
	}
	task := waitTask(t, server.URL, started.Task.ID)
	if task.Status != "failed" {
		t.Fatalf("expected task failure after source change, got %+v", task)
	}
	var detail FilterDetailResponse
	getJSON(t, server.URL+"/api/filters/"+started.Filter.ID, &detail)
	if detail.Snapshot != nil {
		t.Fatal("a stale snapshot must not be committed after source changes")
	}
	if detail.Filter.Status != statusNeedsAttention {
		t.Fatalf("expected needs_attention, got %s", detail.Filter.Status)
	}
}

func stateReadyForExecution(result InterpretResponse) bool {
	return len(result.Issues) == 0 && result.PreviewToken != ""
}

func TestSourceUpdateAndPermissionRevokeAreItemized(t *testing.T) {
	server, _, _, _ := newTestServer(t, 5*time.Millisecond)
	interpreted := interpret(t, server.URL, "年度收入超过 500 万，客户状态是重点客户")
	result := execute(t, server.URL, interpreted)
	filterID := result.Filter.ID

	var mutation DemoMutationResponse
	code := postJSON(t, server.URL+"/api/demo/source-update", map[string]string{"field": "status"}, &mutation)
	if code != http.StatusOK {
		t.Fatalf("source update returned %d", code)
	}
	if mutation.Report.RecalculatedConditions != 1 {
		t.Fatalf("expected exactly one recalculated condition, got %+v", mutation.Report)
	}

	var detail FilterDetailResponse
	getJSON(t, server.URL+"/api/filters/"+filterID, &detail)
	statusNode := leafByField(detail.Snapshot, "status")
	revenueNode := leafByField(detail.Snapshot, "revenue")
	if statusNode.NodeID == "" || revenueNode.NodeID == "" {
		t.Fatalf("missing expected leaves: %+v", detail.Snapshot.LeafResults)
	}
	if len(detail.Snapshot.RecalculatedNodeIDs) != 1 || detail.Snapshot.RecalculatedNodeIDs[0] != statusNode.NodeID {
		t.Fatalf("unexpected recalculated nodes: %v", detail.Snapshot.RecalculatedNodeIDs)
	}
	if statusNode.Status != leafSourceUpdate {
		t.Fatalf("expected status leaf to be source_updated, got %s", statusNode.Status)
	}
	if revenueNode.Status != leafActive {
		t.Fatalf("expected revenue leaf to remain active, got %s", revenueNode.Status)
	}

	code = postJSON(t, server.URL+"/api/demo/permission-revoke", map[string]string{"permission": "finance.read"}, &mutation)
	if code != http.StatusOK {
		t.Fatalf("permission revoke returned %d", code)
	}
	getJSON(t, server.URL+"/api/filters/"+filterID, &detail)
	revenueNode = leafByField(detail.Snapshot, "revenue")
	statusNode = leafByField(detail.Snapshot, "status")
	if revenueNode.Status != leafDenied {
		t.Fatalf("expected revenue leaf denied, got %s", revenueNode.Status)
	}
	if statusNode.Status != leafSourceUpdate {
		t.Fatalf("unaffected status leaf should retain prior state, got %s", statusNode.Status)
	}
	if detail.Filter.Status != statusNeedsAttention {
		t.Fatalf("expected needs_attention, got %s", detail.Filter.Status)
	}
	if !containsString(detail.HiddenFields, "年度收入") {
		t.Fatalf("expected hidden revenue field, got %v", detail.HiddenFields)
	}
	for _, column := range detail.Columns {
		if column.Key == "revenue" {
			t.Fatal("revenue column must not be returned without permission")
		}
	}
	for _, record := range detail.Records {
		if _, exposed := record["revenue"]; exposed {
			t.Fatal("revenue value leaked after permission revocation")
		}
	}

	var invalid PreviewResponse
	code = postJSON(t, server.URL+"/api/preview", map[string]any{
		"tree": &TreeNode{
			ID: "root", Kind: nodeGroup, Logic: "AND",
			Children: []*TreeNode{{
				ID: "revenue-only", Kind: nodeCondition, Field: "revenue", Operator: "gte", Value: 100,
			}},
		},
	}, &invalid)
	if code != http.StatusOK || invalid.Valid {
		t.Fatalf("expected invalid preview after revoke, got %d %+v", code, invalid)
	}
	if len(invalid.Issues) == 0 || invalid.Issues[0].Code != "permission_denied" {
		t.Fatalf("expected permission_denied, got %+v", invalid.Issues)
	}

	code = postJSON(t, server.URL+"/api/demo/permission-restore", map[string]string{}, &mutation)
	if code != http.StatusOK {
		t.Fatalf("permission restore returned %d", code)
	}
	getJSON(t, server.URL+"/api/filters/"+filterID, &detail)
	revenueNode = leafByField(detail.Snapshot, "revenue")
	if revenueNode.Status != leafActive {
		t.Fatalf("expected revenue leaf restored, got %s", revenueNode.Status)
	}
	for _, item := range detail.Snapshot.Invalidations {
		if item.NodeID == revenueNode.NodeID && item.Kind == leafDenied {
			t.Fatal("resolved permission invalidation should be removed")
		}
	}
}

func leafByField(snapshot *Snapshot, field string) LeafSnapshot {
	if snapshot == nil {
		return LeafSnapshot{}
	}
	for _, leaf := range snapshot.LeafResults {
		if leaf.Field == field {
			return leaf
		}
	}
	return LeafSnapshot{}
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func TestConditionHashIgnoresIDsAndChildOrder(t *testing.T) {
	left := &TreeNode{
		ID: "root-a", Kind: nodeGroup, Logic: "AND",
		Children: []*TreeNode{
			{ID: "a", Kind: nodeCondition, Field: "status", Operator: "eq", Value: "重点客户"},
			{ID: "b", Kind: nodeCondition, Field: "employees", Operator: "gte", Value: 500.0},
		},
	}
	right := &TreeNode{
		ID: "root-b", Kind: nodeGroup, Logic: "AND",
		Children: []*TreeNode{
			{ID: "b2", Kind: nodeCondition, Field: "employees", Operator: "gte", Value: 500.0},
			{ID: "a2", Kind: nodeCondition, Field: "status", Operator: "eq", Value: "重点客户"},
		},
	}
	if conditionHash(left) != conditionHash(right) {
		t.Fatal("semantically equal trees should share a hash")
	}
	right.Children[0].Value = 501.0
	if conditionHash(left) == conditionHash(right) {
		t.Fatal("different values must produce different hashes")
	}
}

func TestAmbiguityComesFromLocalMock(t *testing.T) {
	server, _, _, _ := newTestServer(t, 5*time.Millisecond)
	interpreted := interpret(t, server.URL, "高价值客户，SaaS 或 金融行业，健康度低于 70")
	if interpreted.MockProvider != "local-mock-v1" {
		t.Fatalf("unexpected provider: %s", interpreted.MockProvider)
	}
	if len(interpreted.Ambiguities) != 1 {
		t.Fatalf("expected one ambiguity, got %+v", interpreted.Ambiguities)
	}
	if len(interpreted.Ambiguities[0].Options) != 2 {
		t.Fatalf("expected two ambiguity options, got %+v", interpreted.Ambiguities[0])
	}
	if interpreted.Estimate.Total == 0 {
		t.Fatal("expected a preview estimate")
	}
}
