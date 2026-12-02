package mock

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"mockcontract/internal/contract"
	"mockcontract/internal/store"
)

const testContract = `{
  "version": "1.0.0",
  "resources": [
    {
      "name": "users", "method": "GET", "path": "/users/{id}",
      "responses": [
        {"status": 200, "kind": "success",
         "schema": {"type": "object", "fields": [{"name": "id", "type": "integer"}]}},
        {"status": 404, "kind": "error", "error": {"code": "nf"}}
      ]
    }
  ],
  "errors": [{"status": 404, "code": "nf", "message": "not found", "description": "missing"}]
}`

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	dir := t.TempDir()
	contractPath := filepath.Join(dir, "contract.json")
	if err := os.WriteFile(contractPath, []byte(testContract), 0o644); err != nil {
		t.Fatal(err)
	}
	c, prov, err := contract.Load(contractPath)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Sync(c, prov); err != nil {
		t.Fatal(err)
	}
	webDir := filepath.Join(dir, "web")
	if err := os.MkdirAll(webDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<html>x</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	st.WebDir = webDir
	srv, err := NewServer(c, st)
	if err != nil {
		t.Fatal(err)
	}
	return srv.Handler()
}

func TestServesSuccessFixtureWith200(t *testing.T) {
	handler := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/users/42", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["id"].(float64); !ok {
		t.Fatalf("fixture missing integer id: %#v", body)
	}
}

func TestServesErrorFixtureWithBoundStatus(t *testing.T) {
	handler := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/users/42?status=404", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	errBody := body["error"].(map[string]any)
	if errBody["code"] != "nf" {
		t.Fatalf("unexpected error body: %#v", body)
	}
}

func TestRejectsUnboundStatus(t *testing.T) {
	handler := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/users/42?status=500", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestErrorDescriptionsServedLocally(t *testing.T) {
	handler := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/mock/errors", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var errors []contract.ErrorDesc
	if err := json.Unmarshal(rec.Body.Bytes(), &errors); err != nil {
		t.Fatal(err)
	}
	if len(errors) != 1 || errors[0].Code != "nf" {
		t.Fatalf("unexpected error descriptions: %#v", errors)
	}
}

func TestPreviewPageServed(t *testing.T) {
	handler := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/preview", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() == "" {
		t.Fatalf("preview page not served: code=%d", rec.Code)
	}
}
