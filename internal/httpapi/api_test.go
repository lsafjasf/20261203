package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"storycards/internal/domain"
	"storycards/internal/service"
	"storycards/internal/store"
)

func setupServer(t *testing.T) (*httptest.Server, *service.Service) {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(st, t.TempDir())
	server := httptest.NewServer(New(svc).Handler())
	t.Cleanup(server.Close)
	return server, svc
}

func postJSON(t *testing.T, url string, payload any) (int, map[string]any) {
	t.Helper()
	data, _ := json.Marshal(payload)
	res, err := http.Post(url, "application/json", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(res.Body).Decode(&body)
	return res.StatusCode, body
}

func TestIssueToCardHTTPFlow(t *testing.T) {
	server, _ := setupServer(t)

	status, body := postJSON(t, server.URL+"/api/issues", map[string]any{
		"stableId":    "ISSUE-1",
		"channel":     "客服",
		"title":       "验证码不显示",
		"reporter":    "王芳",
		"description": "登录页验证码空白",
		"acceptance": []map[string]string{
			{"id": "ac1", "text": "验证码 3 秒内加载", "priority": "P1"},
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("ingest status=%d body=%v", status, body)
	}

	// Re-post identical content: merged without new version.
	status, body = postJSON(t, server.URL+"/api/issues", map[string]any{
		"stableId": "ISSUE-1", "channel": "客服", "title": "验证码不显示",
		"reporter": "王芳", "description": "登录页验证码空白",
		"acceptance": []map[string]string{
			{"id": "ac1", "text": "验证码 3 秒内加载", "priority": "P1"},
		},
	})
	if status != http.StatusOK || body["created"] != false {
		t.Fatalf("identical ingest should merge: status=%d body=%v", status, body)
	}

	status, body = postJSON(t, server.URL+"/api/cards/convert", map[string]any{
		"issueIds": []string{"ISSUE-1"}, "owner": "陈晨",
	})
	if status != http.StatusCreated {
		t.Fatalf("convert status=%d body=%v", status, body)
	}
	card := body
	cardID, _ := card["id"].(string)

	patchJSON := func(payload map[string]any) (int, map[string]any) {
		data, _ := json.Marshal(payload)
		req, _ := http.NewRequest(http.MethodPatch, server.URL+"/api/cards/"+cardID, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}

	status, _ = postJSON(t, server.URL+"/api/cards/"+cardID+"/confirm-owner", map[string]string{"owner": "陈晨"})
	if status != http.StatusOK {
		t.Fatalf("confirm owner status=%d", status)
	}
	status, body = patchJSON(map[string]any{"owner": "新人"})
	if status != http.StatusConflict {
		t.Fatalf("confirmed owner overwrite must be 409, got %d body=%v", status, body)
	}

	// Adding an AC returns scenarios including the new one at v1.
	status, body = patchJSON(map[string]any{
		"acceptance": []map[string]string{{"id": "ac2", "text": "失败时可刷新", "priority": "P2"}},
	})
	if status != http.StatusOK {
		t.Fatalf("add ac status=%d body=%v", status, body)
	}
	scenarios, _ := body["scenarios"].([]any)
	if len(scenarios) != 2 {
		t.Fatalf("want 2 scenarios after adding AC, got %d", len(scenarios))
	}

	// Static index page is served by the native frontend.
	res, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("frontend status=%d", res.StatusCode)
	}
}

func TestCandidatesEndpoint(t *testing.T) {
	server, svc := setupServer(t)
	if _, _, err := svc.IngestIssue(domain.IssueVersion{
		Title: "登录页消息通知缺失", Description: "用户收不到通知", Reporter: "王芳",
		Acceptance: []domain.AcceptanceCriteria{{ID: "ac1", Text: "通知及时展示", Priority: "P1"}},
	}, "ISSUE-2", "客服"); err != nil {
		t.Fatal(err)
	}
	status, body := postJSON(t, server.URL+"/api/candidates", map[string]any{"issueIds": []string{"ISSUE-2"}})
	if status != http.StatusOK {
		t.Fatalf("candidates status=%d body=%v", status, body)
	}
	roles, _ := body["roles"].([]any)
	if len(roles) == 0 {
		t.Fatal("mock must return role candidates")
	}
}
