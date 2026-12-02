package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"diagnosticcase/internal/diag"
)

func TestHandlerServesNativePageAndCaseAPI(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "main.go")
	if err := os.WriteFile(source, []byte("package main\n\nfunc main() {\n\tpanic(\"boom\")\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := diag.NewStore(filepath.Join(root, "data"))
	if err != nil {
		t.Fatal(err)
	}
	aligner, err := diag.NewAligner(root)
	if err != nil {
		t.Fatal(err)
	}
	service := diag.NewService(store, aligner, diag.LocalMock{}, diag.CodeVersion{
		Revision: "test-rev",
		Branch:   "main",
	})
	assets := fstest.MapFS{
		"index.html":  {Data: []byte("<!doctype html><title>Trace Ledger</title>"), Mode: 0o444},
		"app.js":      {Data: []byte("(() => {})();"), Mode: 0o444},
		"styles.css":  {Data: []byte("body{}"), Mode: 0o444},
		"favicon.svg": {Data: []byte("<svg/>"), Mode: 0o444},
	}
	handler := New(service, store, assets, aligner.Root()).Handler()

	indexRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	indexResponse := httptest.NewRecorder()
	handler.ServeHTTP(indexResponse, indexRequest)
	if indexResponse.Code != http.StatusOK {
		t.Fatalf("index status = %d", indexResponse.Code)
	}
	if contentType := indexResponse.Header().Get("Content-Type"); !strings.Contains(contentType, "text/html") {
		t.Fatalf("unexpected index content type: %s", contentType)
	}
	if !strings.Contains(indexResponse.Body.String(), "Trace Ledger") {
		t.Fatal("native diagnostic page was not served")
	}
	if csp := indexResponse.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Fatalf("security header missing: %s", csp)
	}

	assetRequest := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	assetResponse := httptest.NewRecorder()
	handler.ServeHTTP(assetResponse, assetRequest)
	if assetResponse.Code != http.StatusOK || !strings.Contains(assetResponse.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("asset route failed: status=%d type=%s", assetResponse.Code, assetResponse.Header().Get("Content-Type"))
	}

	missingRequest := httptest.NewRequest(http.MethodGet, "/missing", nil)
	missingResponse := httptest.NewRecorder()
	handler.ServeHTTP(missingResponse, missingRequest)
	if missingResponse.Code != http.StatusNotFound {
		t.Fatalf("unknown page should be 404, got %d", missingResponse.Code)
	}

	metaRequest := httptest.NewRequest(http.MethodGet, "/api/meta", nil)
	metaResponse := httptest.NewRecorder()
	handler.ServeHTTP(metaResponse, metaRequest)
	if metaResponse.Code != http.StatusOK {
		t.Fatalf("meta status = %d", metaResponse.Code)
	}

	report := diag.ErrorReport{
		Message:    "panic: boom",
		StackTrace: "main.main()\n\t" + source + ":4 +0x1\n",
		Environment: diag.Environment{
			ID:        "local-test",
			OS:        "linux",
			Arch:      "amd64",
			GoVersion: "go1.24.4",
			Host:      "test-host",
		},
	}
	payload, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	createRequest := httptest.NewRequest(http.MethodPost, "/api/cases", bytes.NewReader(payload))
	createRequest.Header.Set("Content-Type", "application/json")
	createResponse := httptest.NewRecorder()
	handler.ServeHTTP(createResponse, createRequest)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", createResponse.Code, createResponse.Body.String())
	}
	var item diag.Case
	if err := json.Unmarshal(createResponse.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	if item.ID == "" || item.Analysis == nil || len(item.Occurrences) != 1 {
		t.Fatalf("create response incomplete: %#v", item)
	}
	if item.Occurrences[0].Frames[0].Snippet == nil {
		t.Fatal("stack source snippet was not aligned")
	}

	attempt := diag.AttemptInput{
		Name:        "retry",
		Step:        "go test ./...",
		Outcome:     "passed",
		Environment: item.Environments[0],
		Code:        diag.CodeVersion{Revision: "test-rev", Branch: "main"},
	}
	attemptPayload, err := json.Marshal(attempt)
	if err != nil {
		t.Fatal(err)
	}
	attemptRequest := httptest.NewRequest(http.MethodPost, "/api/cases/"+item.ID+"/attempts", bytes.NewReader(attemptPayload))
	attemptRequest.Header.Set("Content-Type", "application/json")
	attemptResponse := httptest.NewRecorder()
	handler.ServeHTTP(attemptResponse, attemptRequest)
	if attemptResponse.Code != http.StatusCreated {
		t.Fatalf("attempt status = %d body=%s", attemptResponse.Code, attemptResponse.Body.String())
	}
	if err := json.Unmarshal(attemptResponse.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	if item.Analysis.Classification != "flaky" {
		t.Fatalf("expected flaky after pass and failure, got %#v", item.Analysis)
	}

	downloadRequest := httptest.NewRequest(http.MethodGet, "/api/cases/"+item.ID+"/download", nil)
	downloadResponse := httptest.NewRecorder()
	handler.ServeHTTP(downloadResponse, downloadRequest)
	if downloadResponse.Code != http.StatusOK {
		t.Fatalf("download status = %d", downloadResponse.Code)
	}
	if disposition := downloadResponse.Header().Get("Content-Disposition"); !strings.Contains(disposition, item.ID) {
		t.Fatalf("download disposition missing: %s", disposition)
	}
}
