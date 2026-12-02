package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"campaignboard/internal/api"
	"campaignboard/internal/engine"
	"campaignboard/internal/mock"
	"campaignboard/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *engine.Service) {
	t.Helper()
	files, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, err := engine.NewService(files, mock.NewGateway())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(api.New(svc).Handler())
	t.Cleanup(srv.Close)
	return srv, svc
}

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var data map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&data)
	return resp.StatusCode, data
}

func TestHealthAndStaticBoard(t *testing.T) {
	srv, _ := newTestServer(t)
	code, health := doJSON(t, "GET", srv.URL+"/api/health", nil)
	if code != http.StatusOK || health["status"] != "ok" {
		t.Fatalf("health 异常: %d %v", code, health)
	}

	for path, want := range map[string]string{"/": "营销活动任务看板", "/app.js": "boot()", "/styles.css": "kanban"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !bytes.Contains(body, []byte(want)) {
			t.Errorf("%s 应包含 %q, status=%d", path, want, resp.StatusCode)
		}
	}
}

func TestCampaignFlowAndChannelCompensationOverHTTP(t *testing.T) {
	srv, _ := newTestServer(t)

	code, created := doJSON(t, "POST", srv.URL+"/api/campaigns", map[string]any{
		"name": "API 测试活动", "goal": "conversion", "channels": []string{"sms"},
		"startDate": "2026-12-10", "endDate": "2026-12-20", "owner": "测试",
	})
	if code != http.StatusCreated {
		t.Fatalf("创建活动状态码 = %d, body=%v", code, created)
	}
	camp := created["campaign"].(map[string]any)
	cid := camp["id"].(string)
	if len(camp["tasks"].([]any)) != 5 {
		t.Fatalf("单渠道应生成 5 个任务, got %d", len(camp["tasks"].([]any)))
	}

	code, got := doJSON(t, "GET", srv.URL+"/api/campaigns/"+cid, nil)
	if code != 200 || got["campaign"] == nil {
		t.Fatalf("查询活动失败: %d %v", code, got)
	}

	// 依赖门禁：发送未满足前置。
	code, errBody := doJSON(t, "POST", srv.URL+"/api/campaigns/"+cid+"/tasks/send-sms/complete", map[string]any{"by": "t"})
	if code != http.StatusConflict {
		t.Fatalf("依赖未完成应 409, got %d (%v)", code, errBody)
	}
	if errBody["error"].(map[string]any)["code"] != "dependency_not_met" {
		t.Errorf("错误码不符: %v", errBody)
	}

	for _, id := range []string{"audience", "creative-sms", "approval-sms"} {
		code, _ = doJSON(t, "POST", srv.URL+"/api/campaigns/"+cid+"/tasks/"+id+"/complete", map[string]any{"by": "t"})
		if code != 200 {
			t.Fatalf("完成 %s 失败: %d", id, code)
		}
	}

	// 锁定任务不可调整顺序。
	code, lockErr := doJSON(t, "POST", srv.URL+"/api/campaigns/"+cid+"/tasks/creative-sms/move",
		map[string]any{"direction": "up"})
	if code != http.StatusConflict || lockErr["error"].(map[string]any)["code"] != "task_locked" {
		t.Fatalf("锁定任务移动应 409 task_locked, got %d %v", code, lockErr)
	}

	// 注入故障并执行发送。
	code, _ = doJSON(t, "POST", srv.URL+"/api/mock/fault", map[string]any{"channel": "sms", "on": true})
	if code != 200 {
		t.Fatalf("故障注入失败: %d", code)
	}
	code, execResp := doJSON(t, "POST", srv.URL+"/api/campaigns/"+cid+"/tasks/send-sms/execute", map[string]any{"by": "周婷"})
	if code != 200 {
		t.Fatalf("执行发送应 200（失败是业务结果）, got %d", code)
	}
	execCamp := execResp["campaign"].(map[string]any)
	send := findTask(execCamp, "send-sms")
	if send["status"] != "failed" {
		t.Fatalf("发送任务应为 failed, got %v", send["status"])
	}

	code, compsResp := doJSON(t, "GET", srv.URL+"/api/compensations", nil)
	if code != 200 {
		t.Fatalf("查询补偿点失败: %d", code)
	}
	points := compsResp["points"].([]any)
	if len(points) != 1 {
		t.Fatalf("应有 1 个补偿点, got %d", len(points))
	}
	cpID := points[0].(map[string]any)["id"].(string)

	// 重试（故障一次性已消费）→ 成功闭环。
	code, compResp := doJSON(t, "POST", srv.URL+"/api/compensations/"+cpID+"/actions/retry", map[string]any{"by": "周婷"})
	if code != 200 {
		t.Fatalf("补偿重试应 200, got %d %v", code, compResp)
	}
	if compResp["ok"] != true {
		t.Fatalf("重试应成功: %v", compResp)
	}
	cp := compResp["compensation"].(map[string]any)
	if cp["status"] != "resolved" {
		t.Errorf("补偿点应 resolved, got %v", cp["status"])
	}

	// 404。
	code, _ = doJSON(t, "GET", srv.URL+"/api/campaigns/cmp_nope", nil)
	if code != http.StatusNotFound {
		t.Errorf("不存在活动应 404, got %d", code)
	}

	// mock 建议端点。
	code, sugg := doJSON(t, "GET", srv.URL+"/api/mock/suggestions?goal=acquisition&channel=douyin", nil)
	if code != 200 || sugg["creative"] == nil || sugg["approval"] == nil || sugg["send"] == nil {
		t.Fatalf("建议端点异常: %d %v", code, sugg)
	}
}

func findTask(camp map[string]any, id string) map[string]any {
	for _, raw := range camp["tasks"].([]any) {
		t := raw.(map[string]any)
		if t["id"] == id {
			return t
		}
	}
	return nil
}
