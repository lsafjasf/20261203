package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"capacityq/internal/budget"
	"capacityq/internal/mock"
	"capacityq/internal/model"
	"capacityq/internal/scheduler"
	"capacityq/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *scheduler.Scheduler) {
	t.Helper()
	plans := map[string]model.Plan{"basic": {Name: "basic", MaxConcurrent: 1}}
	tenants := []model.Tenant{{ID: "a", Plan: "basic", Active: true}}
	bm := budget.NewManager(1, plans, tenants)
	st, err := store.New(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := scheduler.DefaultConfig()
	cfg.TickInterval = 15 * time.Millisecond
	sch := scheduler.New(cfg, bm, st)
	if err := sch.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sch.Stop() })

	gen := mock.New(mock.DefaultConfig(), sch, bm)
	srv := httptest.NewServer(NewServer(sch, gen).Handler())
	t.Cleanup(srv.Close)
	return srv, sch
}

func TestSubmitSearchCancelFlow(t *testing.T) {
	srv, _ := newTestServer(t)
	base := srv.URL

	body := bytes.NewBufferString(`{"tenantId":"a","durationMs":5000}`)
	res, err := http.Post(base+"/api/jobs", "application/json", body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("submit status = %d", res.StatusCode)
	}
	var first model.JobView
	if err := json.NewDecoder(res.Body).Decode(&first); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	// Second job exceeds the single-slot budget and must be queued with ETA.
	res2, err := http.Post(base+"/api/jobs", "application/json",
		bytes.NewBufferString(`{"tenantId":"a","priority":"critical","durationMs":5000}`))
	if err != nil {
		t.Fatal(err)
	}
	var queued model.JobView
	json.NewDecoder(res2.Body).Decode(&queued)
	res2.Body.Close()
	if queued.Status != model.StatusQueued || queued.EstimatedWaitMS <= 0 {
		t.Fatalf("queued job missing queue state/ETA: %+v", queued)
	}

	search, err := http.Get(base + "/api/jobs?q=a&status=queued")
	if err != nil {
		t.Fatal(err)
	}
	var results []model.JobView
	json.NewDecoder(search.Body).Decode(&results)
	search.Body.Close()
	if len(results) != 1 || results[0].ID != queued.ID {
		t.Fatalf("search returned %+v", results)
	}

	cancelRes, err := http.Post(base+"/api/jobs/"+queued.ID+"/cancel", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cancelRes.StatusCode != http.StatusOK {
		t.Fatalf("cancel status = %d", cancelRes.StatusCode)
	}
	cancelRes.Body.Close()

	capRes, err := http.Get(base + "/api/capacity")
	if err != nil {
		t.Fatal(err)
	}
	if capRes.StatusCode != http.StatusOK {
		t.Fatalf("capacity status = %d", capRes.StatusCode)
	}
	capRes.Body.Close()
}

func TestStatusPageAndHealthServed(t *testing.T) {
	srv, _ := newTestServer(t)
	for _, path := range []string{"/", "/static/app.js", "/static/style.css", "/api/health"} {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s status = %d", path, res.StatusCode)
		}
		res.Body.Close()
	}
}

func TestUnknownTenantRejected(t *testing.T) {
	srv, _ := newTestServer(t)
	res, err := http.Post(srv.URL+"/api/jobs", "application/json",
		bytes.NewBufferString(`{"tenantId":"ghost"}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown tenant, got %d", res.StatusCode)
	}
	res.Body.Close()
}
