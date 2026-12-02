package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"branchd/internal/service"
	"branchd/internal/store"
)

func newTestServer(t *testing.T) (*Server, *service.Service, string) {
	t.Helper()
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	st, err := store.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(st)
	webDir := filepath.Join("..", "..", "web")
	return NewServer(svc, webDir), svc, dataDir
}

func doJSON(t *testing.T, handler http.Handler, method, path string, body any) map[string]any {
	t.Helper()
	rec := doRaw(t, handler, method, path, body)
	out := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %s: %v; body=%s", path, err, rec.Body.String())
		}
	}
	return out
}

func doRaw(t *testing.T, handler http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	var reader *bytes.Buffer
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewBuffer(raw)
	} else {
		reader = bytes.NewBuffer(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code >= 400 {
		t.Fatalf("%s %s -> %d: %s", method, path, rec.Code, rec.Body.String())
	}
	return rec
}

func TestHTTPBranchWorkflow(t *testing.T) {
	server, svc, _ := newTestServer(t)
	handler := server.Handler()

	created := doJSON(t, handler, http.MethodPost, "/api/sessions",
		map[string]string{"title": "http 会话"})
	session := created["session"].(map[string]any)
	sessionID := session["id"].(string)

	doJSON(t, handler, http.MethodPost, "/api/sessions/"+sessionID+"/messages",
		map[string]string{"content": "共享目标", "effectTarget": "shared/x.md"})

	branchesRec := doRaw(t, handler, http.MethodGet,
		"/api/sessions/"+sessionID+"/branches", nil)
	var branches []map[string]any
	_ = json.Unmarshal(branchesRec.Body.Bytes(), &branches)
	mainID := branches[0]["id"].(string)

	forkA := doJSON(t, handler, http.MethodPost,
		"/api/sessions/"+sessionID+"/branches", map[string]string{"name": "a"})
	aID := forkA["id"].(string)
	doJSON(t, handler, http.MethodPost,
		"/api/sessions/"+sessionID+"/switch/"+aID, nil)
	doJSON(t, handler, http.MethodPost, "/api/sessions/"+sessionID+"/messages",
		map[string]string{"content": "a 修改", "effectTarget": "shared/x.md"})

	doJSON(t, handler, http.MethodPost,
		"/api/sessions/"+sessionID+"/switch/"+mainID, nil)
	forkB := doJSON(t, handler, http.MethodPost,
		"/api/sessions/"+sessionID+"/branches", map[string]string{"name": "b"})
	bID := forkB["id"].(string)
	doJSON(t, handler, http.MethodPost,
		"/api/sessions/"+sessionID+"/switch/"+bID, nil)
	doJSON(t, handler, http.MethodPost, "/api/sessions/"+sessionID+"/messages",
		map[string]string{"content": "b 修改", "effectTarget": "shared/x.md"})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost,
		"/api/sessions/"+sessionID+"/merges",
		bytes.NewBufferString(`{"sourceBranchId":"`+aID+`","targetBranchId":"`+bID+`"}`))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("merge status = %d, want 409 conflict", rec.Code)
	}
	preview := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	merge := preview["merge"].(map[string]any)
	mergeID := merge["id"].(string)

	conflictsRec := doRaw(t, handler, http.MethodGet,
		"/api/merges/"+mergeID+"/conflicts", nil)
	var conflicts []map[string]any
	_ = json.Unmarshal(conflictsRec.Body.Bytes(), &conflicts)
	if len(conflicts) == 0 {
		t.Fatal("expected persisted conflict")
	}
	conflictID := conflicts[0]["id"].(string)
	doJSON(t, handler, http.MethodPost,
		"/api/conflicts/"+conflictID+"/resolve",
		map[string]string{"resolution": "target"})
	completed := doJSON(t, handler, http.MethodPost,
		"/api/merges/"+mergeID+"/complete", nil)
	if completed["status"] != "resolved" {
		t.Fatalf("status = %v", completed["status"])
	}

	compare := doJSON(t, handler, http.MethodGet,
		"/api/compare?source="+aID+"&target="+bID, nil)
	if compare["configDiff"] == nil {
		t.Fatal("compare must include config diff")
	}

	exportRec := httptest.NewRecorder()
	exportReq := httptest.NewRequest(http.MethodGet,
		"/api/sessions/"+sessionID+"/export/"+bID, nil)
	handler.ServeHTTP(exportRec, exportReq)
	if exportRec.Code != http.StatusOK {
		t.Fatalf("export code = %d", exportRec.Code)
	}
	if exportRec.Header().Get("Content-Disposition") == "" {
		t.Fatal("export must set download header")
	}

	// Static asset serving through the same mux.
	indexRec := httptest.NewRecorder()
	indexReq := httptest.NewRequest(http.MethodGet, "/", nil)
	handler.ServeHTTP(indexRec, indexReq)
	if indexRec.Code != http.StatusOK {
		t.Fatalf("index.html code = %d", indexRec.Code)
	}

	_ = svc
}
