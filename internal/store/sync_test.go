package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mockcontract/internal/contract"
)

const baseContract = `{
  "version": "1.0.0",
  "resources": [
    {
      "name": "users", "method": "GET", "path": "/users/{id}",
      "responses": [
        {
          "status": 200, "kind": "success",
          "schema": {"type": "object", "fields": [
            {"name": "id", "type": "integer"},
            {"name": "name", "type": "string"}
          ]}
        },
        {"status": 404, "kind": "error", "error": {"code": "user_not_found"}}
      ]
    }
  ],
  "errors": [
    {"status": 404, "code": "user_not_found", "message": "not found"}
  ]
}`

func writeContract(t *testing.T, dir, content string) (*contract.Contract, contract.Provenance) {
	t.Helper()
	path := filepath.Join(dir, "contract.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	c, prov, err := contract.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return c, prov
}

func openStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const user200 = "GET /users/{id} -> 200"

func TestSyncGeneratesThenReuses(t *testing.T) {
	s := openStore(t)
	dir := t.TempDir()
	c, prov := writeContract(t, dir, baseContract)
	report, err := s.Sync(c, prov)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Generated) != 2 || report.Generated[0] != user200 {
		t.Fatalf("unexpected generated report: %#v", report.Generated)
	}

	report2, err := s.Sync(c, prov)
	if err != nil {
		t.Fatal(err)
	}
	if len(report2.Reused) != 2 || len(report2.Snapshots) != 0 {
		t.Fatalf("expected reuse without snapshots, got %#v", report2)
	}
}

func TestSyncInvalidatesOnFieldDelete(t *testing.T) {
	s := openStore(t)
	c, prov := writeContract(t, t.TempDir(), baseContract)
	if _, err := s.Sync(c, prov); err != nil {
		t.Fatal(err)
	}
	before, _, err := s.ReadFixture(user200)
	if err != nil {
		t.Fatal(err)
	}

	changed := `{
	  "version": "1.1.0",
	  "resources": [{
	    "name": "users", "method": "GET", "path": "/users/{id}",
	    "responses": [
	      {"status": 200, "kind": "success",
	       "schema": {"type": "object", "fields": [{"name": "id", "type": "integer"}]}},
	      {"status": 404, "kind": "error", "error": {"code": "user_not_found"}}
	    ]
	  }],
	  "errors": [{"status": 404, "code": "user_not_found", "message": "not found"}]
	}`
	c2, prov2 := writeContract(t, t.TempDir(), changed)
	report, err := s.Sync(c2, prov2)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Invalid) != 1 || report.Invalid[0] != user200 {
		t.Fatalf("expected invalidation, got %#v", report.Invalid)
	}
	after, _, err := s.ReadFixture(user200)
	if err != nil {
		t.Fatal(err)
	}
	if before.Fingerprint == after.Fingerprint {
		t.Fatal("fingerprint did not change after field deletion")
	}
	if _, exists := after.Body.(map[string]any)["name"]; exists {
		t.Fatal("deleted field still present in regenerated fixture")
	}
}

func TestSyncInvalidatesOnStatusChange(t *testing.T) {
	s := openStore(t)
	c, prov := writeContract(t, t.TempDir(), baseContract)
	if _, err := s.Sync(c, prov); err != nil {
		t.Fatal(err)
	}

	changed := `{
	  "version": "1.2.0",
	  "resources": [{
	    "name": "users", "method": "GET", "path": "/users/{id}",
	    "responses": [
	      {"status": 200, "kind": "success",
	       "schema": {"type": "object", "fields": [
	         {"name": "id", "type": "integer"},
	         {"name": "name", "type": "string"}
	       ]}},
	      {"status": 403, "kind": "error", "error": {"code": "forbidden"}}
	    ]
	  }],
	  "errors": [{"status": 403, "code": "forbidden", "message": "forbidden"}]
	}`
	c2, prov2 := writeContract(t, t.TempDir(), changed)
	report, err := s.Sync(c2, prov2)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Generated) != 1 || report.Generated[0] != "GET /users/{id} -> 403" {
		t.Fatalf("expected new 403 fixture, got %#v", report.Generated)
	}
	if len(report.Invalid) != 1 || report.Invalid[0] != "GET /users/{id} -> 404" {
		t.Fatalf("expected old 404 invalidated, got %#v", report.Invalid)
	}
}

func TestManualFixtureIsRetainedOnInvalidation(t *testing.T) {
	s := openStore(t)
	c, prov := writeContract(t, t.TempDir(), baseContract)
	if _, err := s.Sync(c, prov); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkManual(user200); err != nil {
		t.Fatal(err)
	}
	manual, _, err := s.ReadFixture(user200)
	if err != nil {
		t.Fatal(err)
	}
	if !manual.Manual {
		t.Fatal("manual flag not persisted")
	}

	changed := `{
	  "version": "1.3.0",
	  "resources": [{
	    "name": "users", "method": "GET", "path": "/users/{id}",
	    "responses": [
	      {"status": 200, "kind": "success",
	       "schema": {"type": "object", "fields": [
	         {"name": "id", "type": "string"},
	         {"name": "name", "type": "string"}
	       ]}},
	      {"status": 404, "kind": "error", "error": {"code": "user_not_found"}}
	    ]
	  }],
	  "errors": [{"status": 404, "code": "user_not_found", "message": "not found"}]
	}`
	c2, prov2 := writeContract(t, t.TempDir(), changed)
	report, err := s.Sync(c2, prov2)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Conflicts) != 1 {
		t.Fatalf("expected one conflict, got %#v", report.Conflicts)
	}
	state, err := s.LoadState()
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Conflicts) != 1 {
		t.Fatalf("conflict not recorded in state: %#v", state.Conflicts)
	}
	backup := state.Conflicts[0].BackupFile
	raw, err := os.ReadFile(filepath.Join(s.Root, backup))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"manual": true`) {
		t.Fatal("backup does not retain the manual fixture")
	}
	regenerated, _, err := s.ReadFixture(user200)
	if err != nil {
		t.Fatal(err)
	}
	if regenerated.Manual {
		t.Fatal("regenerated fixture must not inherit the manual flag")
	}
}
