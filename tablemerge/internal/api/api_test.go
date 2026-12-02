package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"tablemerge/internal/model"
	"tablemerge/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st := store.New(t.TempDir())
	return httptest.NewServer(New(st).Handler()), st
}

func postJSON(t *testing.T, url string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	resp, err := http.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestSuggestionEndpointShowsUniquenessAndRisk(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()

	status, body := postJSON(t, srv.URL+"/api/suggestions", map[string]any{
		"leftKeys":  []string{"id"},
		"rightKeys": []string{"customer_id"},
	})
	if status != http.StatusOK {
		t.Fatalf("status %d body %v", status, body)
	}
	rel := body["relationship"].(map[string]any)
	if rel["cardinality"] != "1:N" {
		t.Fatalf("expected 1:N, got %v", rel)
	}
	risks := body["risks"].([]any)
	if len(risks) != 4 {
		t.Fatalf("expected risks for 4 join types, got %d", len(risks))
	}
}

func TestFullWorkflowLockMergeDriftRollback(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()

	status, body := postJSON(t, srv.URL+"/api/configs", map[string]any{
		"leftKeys": []string{"id"}, "rightKeys": []string{"customer_id"},
		"joinType": "left",
	})
	if status != http.StatusCreated {
		t.Fatalf("create config: %d %v", status, body)
	}
	id := body["id"].(string)

	// Confirm a transform on the name mapping.
	cfgResp, err := http.Get(srv.URL + "/api/configs/" + id)
	if err != nil {
		t.Fatal(err)
	}
	var cfg model.JoinConfig
	_ = json.NewDecoder(cfgResp.Body).Decode(&cfg)
	cfgResp.Body.Close()
	for i := range cfg.Mappings {
		if cfg.Mappings[i].OutputAlias == "name" {
			cfg.Mappings[i].Confirmed = true
			cfg.Mappings[i].Transform = model.Transform{Kind: "upper"}
		}
	}
	raw, _ := json.Marshal(map[string]any{"mappings": cfg.Mappings})
	put, err := http.NewRequest(http.MethodPut, srv.URL+"/api/configs/"+id, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	put.Header.Set("Content-Type", "application/json")
	putResp, err := http.DefaultClient.Do(put)
	if err != nil {
		t.Fatal(err)
	}
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("update config: %d", putResp.StatusCode)
	}
	var preview model.PreviewResult
	_ = json.NewDecoder(putResp.Body).Decode(&preview)
	putResp.Body.Close()
	if preview.TotalOutputRows != 5 {
		t.Fatalf("expected 5 preview rows, got %d", preview.TotalOutputRows)
	}

	// Recompute after a key change must keep the confirmed transform.
	// Use a valid composite key pair so the stored config stays usable.
	raw, _ = json.Marshal(map[string]any{
		"leftKeys":  []string{"id", "name"},
		"rightKeys": []string{"customer_id", "status"},
	})
	put, _ = http.NewRequest(http.MethodPut, srv.URL+"/api/configs/"+id, bytes.NewReader(raw))
	put.Header.Set("Content-Type", "application/json")
	putResp, _ = http.DefaultClient.Do(put)
	var preview2 model.PreviewResult
	_ = json.NewDecoder(putResp.Body).Decode(&preview2)
	putResp.Body.Close()
	found := false
	for _, m := range preview2.Mappings {
		if m.OutputAlias == "name" && m.Confirmed && m.Transform.Kind == "upper" {
			found = true
		}
	}
	if !found {
		t.Fatal("confirmed transform lost after key recompute")
	}

	// Switch back to the original key and lock.
	raw, _ = json.Marshal(map[string]any{
		"leftKeys": []string{"id"}, "rightKeys": []string{"customer_id"},
	})
	put, _ = http.NewRequest(http.MethodPut, srv.URL+"/api/configs/"+id, bytes.NewReader(raw))
	put.Header.Set("Content-Type", "application/json")
	putResp, _ = http.DefaultClient.Do(put)
	putResp.Body.Close()

	lockResp, err := http.Post(srv.URL+"/api/configs/"+id+"/lock", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	if lockResp.StatusCode != http.StatusOK {
		t.Fatalf("lock: %d", lockResp.StatusCode)
	}
	lockResp.Body.Close()

	// Drift then merge must be rejected.
	driftResp, err := http.Post(srv.URL+"/api/dev/drift/orders", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	driftResp.Body.Close()
	mergeResp, err := http.Post(srv.URL+"/api/configs/"+id+"/merge", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	if mergeResp.StatusCode != http.StatusConflict {
		t.Fatalf("merge after drift should be 409, got %d", mergeResp.StatusCode)
	}
	mergeResp.Body.Close()
}
