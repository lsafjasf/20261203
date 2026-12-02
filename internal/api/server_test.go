package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"codereview/internal/models"
	"codereview/internal/store"
)

func newTestServer(t *testing.T) (*Server, *models.Finding) {
	t.Helper()
	root := t.TempDir()
	webDir := filepath.Join(root, "web")
	if err := os.MkdirAll(webDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<html>ok</html>"), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := store.New(filepath.Join(root, "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.MergeThreads([]store.MergeInput{{
		Thread:          models.Thread{ID: "t1", File: "a.go", Line: 2, Author: "alice", Body: "bug"},
		CategorySuggest: "bug",
		SeveritySuggest: "high",
	}})
	if err != nil {
		t.Fatal(err)
	}
	findings, _ := st.Snapshot()
	return New(st, nil, webDir), findings[0]
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestConflictAndLockedStatusCodes(t *testing.T) {
	srv, finding := newTestServer(t)
	h := srv.Handler()

	rec := doJSON(t, h, http.MethodPut, "/api/findings/"+finding.ID+"/category",
		store.EditRequest{Author: "alice", Value: "style", BaseRevision: 0})
	if rec.Code != http.StatusOK {
		t.Fatalf("category update: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, h, http.MethodPut, "/api/findings/"+finding.ID+"/category",
		store.EditRequest{Author: "bob", Value: "security", BaseRevision: 0})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rec.Code)
	}

	rec = doJSON(t, h, http.MethodPut, "/api/findings/"+finding.ID+"/severity-lock",
		lockRequest{Author: "alice", Locked: true})
	if rec.Code != http.StatusOK {
		t.Fatalf("lock: %d", rec.Code)
	}

	rec = doJSON(t, h, http.MethodPut, "/api/findings/"+finding.ID+"/severity",
		store.EditRequest{Author: "bob", Value: "low", BaseRevision: 2})
	if rec.Code != http.StatusLocked {
		t.Fatalf("expected 423, got %d", rec.Code)
	}
}

func TestResolveDoesNotChangeViaList(t *testing.T) {
	srv, finding := newTestServer(t)
	h := srv.Handler()

	rec := doJSON(t, h, http.MethodPut, "/api/findings/"+finding.ID+"/resolve",
		resolveRequest{Author: "lead", Resolved: true})
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve: %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/findings?status=resolved", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d", rec.Code)
	}
	var payload struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Count != 1 {
		t.Fatalf("expected 1 resolved finding, got %d", payload.Count)
	}
}

func TestStaticIndexServed(t *testing.T) {
	srv, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("ok")) {
		t.Fatalf("static page not served: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMetaEndpoint(t *testing.T) {
	srv, _ := newTestServer(t)
	rec := doJSON(t, srv.Handler(), http.MethodGet, "/api/meta", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("meta: %d", rec.Code)
	}
}
