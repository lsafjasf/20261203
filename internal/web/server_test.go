package web

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"appealguard/internal/moderation"
	"appealguard/internal/service"
	"appealguard/internal/store"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	seed, err := os.ReadFile(filepath.Join("..", "..", "data", "rules.json"))
	if err != nil {
		t.Fatalf("read rules seed: %v", err)
	}
	st, err := store.New(dir, seed)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(st, moderation.New())
	if err := svc.SeedIfEmpty(false); err != nil {
		t.Fatal(err)
	}
	static := os.DirFS(filepath.Join("..", "..", "web"))
	if _, err := fs.Stat(static, "index.html"); err != nil {
		t.Fatalf("web assets not found: %v", err)
	}
	srv := New(svc, static)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, ts
}

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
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
		t.Fatalf("request %s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	var payload map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&payload)
	return resp.StatusCode, payload
}

func doJSONArray(t *testing.T, method, url string, body any) (int, []any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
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
		t.Fatalf("request %s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	var arr []any
	_ = json.NewDecoder(resp.Body).Decode(&arr)
	return resp.StatusCode, arr
}

func TestHealthCatalogAndNativePage(t *testing.T) {
	_, ts := newTestServer(t)
	code, health := doJSON(t, "GET", ts.URL+"/api/health", nil)
	if code != 200 || health["status"] != "ok" {
		t.Fatalf("health = %d %v", code, health)
	}
	code, catalog := doJSON(t, "GET", ts.URL+"/api/mock/catalog", nil)
	if code != 200 {
		t.Fatalf("catalog status %d", code)
	}
	cats, ok := catalog["categories"].([]any)
	if !ok || len(cats) < 7 {
		t.Fatalf("mock categories missing: %v", catalog)
	}

	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 4096)
	n, _ := resp.Body.Read(buf)
	html := string(buf[:n])
	if resp.StatusCode != 200 || !contains(html, "内容安全申诉工作台") || !contains(html, "/app.js") {
		t.Fatalf("index page wrong: status=%d html=%s", resp.StatusCode, html)
	}
	if contains(toLower(html), "react") || contains(toLower(html), "vue") || contains(toLower(html), "cdn") {
		t.Fatal("appeal page must be native HTML/JS without frameworks/CDN")
	}
	for _, asset := range []string{"/app.js", "/styles.css"} {
		r, err := http.Get(ts.URL + asset)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != 200 {
			t.Fatalf("%s -> %d", asset, r.StatusCode)
		}
	}
}

func TestHTTPAppealFlowAndDecision(t *testing.T) {
	_, ts := newTestServer(t)
	code, out := doJSON(t, "POST", ts.URL+"/api/outputs", map[string]any{
		"contentId": "http-1", "author": "alice", "text": "你这个废物东西",
	})
	if code != 201 {
		t.Fatalf("create output: %d %v", code, out)
	}
	outID := out["id"].(string)
	hits := out["hits"].([]any)
	first := hits[0].(map[string]any)
	fragID := first["id"].(string)
	orig := first["text"].(string)

	code, appeal := doJSON(t, "POST", ts.URL+"/api/appeals", map[string]any{
		"originalOutputId": outID,
		"appellant":        "alice",
		"reason":           "语境误伤，申请复核",
		"edits": []map[string]any{{
			"fragmentId": fragID, "original": orig, "revised": "请文明交流",
		}},
	})
	if code != 201 {
		t.Fatalf("create appeal: %d %v", code, appeal)
	}
	appealID := appeal["id"].(string)
	if appeal["ruleVersion"] != "rv-2026.11.15" {
		t.Fatalf("appeal not bound to current rule version: %v", appeal["ruleVersion"])
	}

	code, decided := doJSON(t, "POST", ts.URL+"/api/appeals/"+appealID+"/decide", map[string]any{
		"reviewer": "rev-http", "verdict": "approved", "note": "确认误伤", "expectedVersion": 1,
	})
	if code != 200 {
		t.Fatalf("decide: %d %v", code, decided)
	}
	ap := decided["appeal"].(map[string]any)
	if ap["status"] != "approved" {
		t.Fatalf("decision response status = %v", ap["status"])
	}
	code, got := doJSON(t, "GET", ts.URL+"/api/appeals/"+appealID, nil)
	if code != 200 || got["status"] != "approved" {
		t.Fatalf("get appeal after decide: %d %v", code, got)
	}

	// Rules view shows the corresponding rule revoked.
	code, rules := doJSON(t, "GET", ts.URL+"/api/rules", nil)
	if code != 200 {
		t.Fatalf("rules: %d", code)
	}
	revokes := rules["revocations"].(map[string]any)
	if _, ok := revokes["R-ABUSE-001"]; !ok {
		t.Fatalf("R-ABUSE-001 should be revoked: %v", revokes)
	}
}

func TestHTTPConcurrentDecisionsOneWinner(t *testing.T) {
	_, ts := newTestServer(t)
	_, out := doJSON(t, "POST", ts.URL+"/api/outputs", map[string]any{
		"contentId": "conc", "author": "bob", "text": "你给我滚蛋",
	})
	outID := out["id"].(string)
	hits := out["hits"].([]any)
	frag := hits[0].(map[string]any)
	_, appeal := doJSON(t, "POST", ts.URL+"/api/appeals", map[string]any{
		"originalOutputId": outID, "appellant": "bob",
		"edits": []map[string]any{{"fragmentId": frag["id"], "original": frag["text"], "revised": "请离开"}},
	})
	appealID := appeal["id"].(string)

	const n = 12
	var wg sync.WaitGroup
	var mu sync.Mutex
	wins, conflicts := 0, 0
	statuses := make(chan int, n)
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			code, _ := doJSON(t, "POST", ts.URL+"/api/appeals/"+appealID+"/decide", map[string]any{
				"reviewer": "multi-" + strconv.Itoa(i), "verdict": "approved", "expectedVersion": 1,
			})
			statuses <- code
			mu.Lock()
			if code == 200 {
				wins++
			} else if code == 409 {
				conflicts++
			}
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	close(statuses)
	if wins != 1 || conflicts != n-1 {
		t.Fatalf("http concurrency wins=%d conflicts=%d (want 1/%d)", wins, conflicts, n-1)
	}
	_, got := doJSON(t, "GET", ts.URL+"/api/appeals/"+appealID, nil)
	history := got["history"].([]any)
	if len(history) != 1 {
		t.Fatalf("persisted history len = %d, want 1", len(history))
	}
}

func TestHTTPValidationAndRollback(t *testing.T) {
	_, ts := newTestServer(t)
	// Invalid JSON body.
	resp, err := http.Post(ts.URL+"/api/appeals", "application/json", bytes.NewReader([]byte("{not-json")))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Fatalf("invalid json status = %d", resp.StatusCode)
	}
	// Unknown fragment -> 400 with code.
	code, body := doJSON(t, "POST", ts.URL+"/api/appeals", map[string]any{
		"originalOutputId": "OUT-0001", "edits": []map[string]any{{"fragmentId": "HIT-X", "revised": "y"}},
	})
	if code != 400 || body["code"] != "bad_request" {
		t.Fatalf("unknown fragment: %d %v", code, body)
	}
	// Missing appeal -> 404.
	code, _ = doJSON(t, "POST", ts.URL+"/api/appeals/APL-NOPE/decide", map[string]any{"reviewer": "r", "verdict": "approved"})
	if code != 404 {
		t.Fatalf("decide missing appeal status = %d", code)
	}
	// Rollback to v1; seeded approved appeal keeps v2 binding.
	code, rb := doJSON(t, "POST", ts.URL+"/api/rules/rollback", map[string]any{
		"actor": "admin", "toVersion": "rv-2026.09.01",
	})
	if code != 200 || rb["activeVersion"] != "rv-2026.09.01" {
		t.Fatalf("rollback: %d %v", code, rb)
	}
	code, appealList := doJSONArray(t, "GET", ts.URL+"/api/appeals", nil)
	if code != 200 {
		t.Fatalf("list appeals %d", code)
	}
	for _, item := range appealList {
		a := item.(map[string]any)
		if a["status"] == "approved" && a["ruleVersion"] != "rv-2026.11.15" {
			t.Fatalf("rollback rewrote appeal rule binding: %v", a["ruleVersion"])
		}
	}
	code, audit := doJSONArray(t, "GET", ts.URL+"/api/audit?limit=50", nil)
	if code != 200 {
		t.Fatalf("audit status %d", code)
	}
	if len(audit) == 0 {
		t.Fatal("audit log should contain seed/operation entries")
	}
}

func contains(s, sub string) bool {
	return strings.Contains(s, sub)
}

func toLower(s string) string {
	return strings.ToLower(s)
}
