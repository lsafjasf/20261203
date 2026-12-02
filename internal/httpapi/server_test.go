package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"readinglist/internal/service"
	"readinglist/internal/store"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("打开库失败: %v", err)
	}
	svc := service.New(db)
	if err := svc.SeedIfEmpty(); err != nil {
		t.Fatalf("种子失败: %v", err)
	}
	return New(svc)
}

func TestRecommendationAndRevokeEndpoints(t *testing.T) {
	server := newTestServer(t)

	request := httptest.NewRequest(http.MethodGet,
		"/api/recommendations?projectId=prj-alpha", nil)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("列表接口状态码 %d", response.Code)
	}
	var recs []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &recs); err != nil {
		t.Fatalf("响应解析失败: %v", err)
	}
	if len(recs) == 0 {
		t.Fatal("种子推荐不应为空")
	}

	var pinnedID string
	for _, rec := range recs {
		if rec["resource"].(map[string]any)["id"] == "art-001" {
			pinnedID = rec["id"].(string)
		}
	}

	body := bytes.NewBufferString(`{"pinned":true}`)
	pinRequest := httptest.NewRequest(http.MethodPost,
		"/api/recommendations/"+pinnedID+"/pin", body)
	pinResponse := httptest.NewRecorder()
	server.ServeHTTP(pinResponse, pinRequest)
	if pinResponse.Code != http.StatusOK {
		t.Fatalf("固定接口状态码 %d", pinResponse.Code)
	}

	revokeBody := bytes.NewBufferString(`{"role":"member","permission":"contact.view"}`)
	revokeRequest := httptest.NewRequest(http.MethodPost,
		"/api/projects/prj-alpha/revoke", revokeBody)
	revokeResponse := httptest.NewRecorder()
	server.ServeHTTP(revokeResponse, revokeRequest)
	if revokeResponse.Code != http.StatusOK {
		t.Fatalf("撤销权限接口状态码 %d: %s",
			revokeResponse.Code, revokeResponse.Body.String())
	}

	request = httptest.NewRequest(http.MethodGet,
		"/api/recommendations?projectId=prj-alpha", nil)
	response = httptest.NewRecorder()
	server.ServeHTTP(response, request)
	_ = json.Unmarshal(response.Body.Bytes(), &recs)
	for _, rec := range recs {
		if rec["resource"].(map[string]any)["id"] == "con-001" && rec["active"].(bool) {
			t.Fatal("权限撤销后联系人推荐应已撤下")
		}
	}
}

func TestUnknownProjectReturnsNotFound(t *testing.T) {
	server := newTestServer(t)
	request := httptest.NewRequest(http.MethodGet,
		"/api/recommendations?projectId=missing", nil)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("未知项目应返回 404，实际 %d", response.Code)
	}
}

func TestStaticIndexServed(t *testing.T) {
	server := newTestServer(t)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("阅读清单页应返回 200，实际 %d", response.Code)
	}
}
