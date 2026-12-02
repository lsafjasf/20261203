package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"incidentretro/internal/retro"
)

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "retrospective.json")
	store, err := retro.OpenFileStoreWithClock(path, func() time.Time { return now })
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	service := retro.NewService(store, func() time.Time { return now })
	server := httptest.NewServer(New(service, Assets(), log.New(io.Discard, "", 0)))
	t.Cleanup(server.Close)
	return server
}

func TestStateAndStaticPage(t *testing.T) {
	server := testServer(t)
	response, err := http.Get(server.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("state status = %d", response.StatusCode)
	}
	var state retro.State
	if err := json.NewDecoder(response.Body).Decode(&state); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if len(state.Timeline) != 4 || len(state.Hypotheses) != 3 || len(state.Evidence) != 5 {
		t.Fatalf("unexpected seed state: %#v", state)
	}
	if response.Header.Get("Content-Security-Policy") == "" {
		t.Fatal("missing security headers")
	}

	page, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	body, _ := io.ReadAll(page.Body)
	for _, marker := range []string{"时间线", "原因假设", "冲突证据", "/app.js"} {
		if !strings.Contains(string(body), marker) {
			t.Fatalf("page missing %q", marker)
		}
	}
}

func TestHTTPConflictsAreItemized(t *testing.T) {
	server := testServer(t)
	body := `{"updates":[` +
		`{"kind":"hypothesis","id":"H1","expectedVersion":1,"fields":{"statement":"旧页面提交"}},` +
		`{"kind":"action","id":"A1","expectedVersion":1,"fields":{"status":"已完成"}}]}`
	response, err := http.Post(server.URL+"/api/edits", "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusConflict {
		raw, _ := io.ReadAll(response.Body)
		t.Fatalf("status = %d, body = %s", response.StatusCode, raw)
	}
	var payload struct {
		Conflicts []retro.Conflict `json:"conflicts"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatalf("decode conflict response: %v", err)
	}
	if len(payload.Conflicts) != 2 {
		t.Fatalf("want two item conflicts, got %#v", payload.Conflicts)
	}
	for _, conflict := range payload.Conflicts {
		if len(conflict.Fields) < 2 {
			t.Fatalf("conflict for %s is not field-itemized: %#v", conflict.ID, conflict.Fields)
		}
	}
}
