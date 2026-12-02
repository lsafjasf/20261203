package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"

	"testcase-gen/internal/gen"
)

type server struct {
	engine *gen.Engine
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataDir := flag.String("data", "data", "JSON data directory")
	flag.Parse()

	store, err := gen.OpenStore(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	s := &server{engine: gen.NewEngine(store)}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/contracts", s.listContracts)
	mux.HandleFunc("POST /api/contracts", s.upsertContract)
	mux.HandleFunc("DELETE /api/contracts/{id}", s.deleteContract)
	mux.HandleFunc("GET /api/cases", s.listCases)
	mux.HandleFunc("POST /api/generate/{contractId}", s.generate)
	mux.HandleFunc("POST /api/cases/{id}/manual", s.markManual)
	mux.HandleFunc("GET /api/coverage", s.coverage)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	log.Printf("listening on %s, data dir %s", *addr, *dataDir)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func (s *server) listContracts(w http.ResponseWriter, r *http.Request) {
	s.engine.Store.Lock()
	defer s.engine.Store.Unlock()
	type view struct {
		*gen.Contract
		Snapshot string `json:"snapshot"`
	}
	out := []view{}
	for _, c := range s.engine.Store.Contracts {
		out = append(out, view{c, gen.Snapshot(c)})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) upsertContract(w http.ResponseWriter, r *http.Request) {
	var c gen.Contract
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if c.ID == "" || c.Method == "" || c.Path == "" {
		writeErr(w, http.StatusBadRequest, errMissing("id, method, path"))
		return
	}
	if c.Framework == "" {
		c.Framework = "go test"
	}
	if c.FrameworkVersion == "" {
		c.FrameworkVersion = "go1.24"
	}
	stale, changed, err := s.engine.UpsertContract(&c)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"snapshot":    gen.Snapshot(&c),
		"changed":     changed,
		"staleMarked": stale,
	})
}

func (s *server) deleteContract(w http.ResponseWriter, r *http.Request) {
	if err := s.engine.DeleteContract(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) listCases(w http.ResponseWriter, r *http.Request) {
	s.engine.Store.Lock()
	defer s.engine.Store.Unlock()
	contractID := r.URL.Query().Get("contractId")
	out := []*gen.TestCase{}
	for _, tc := range s.engine.Store.OrderedCases() {
		if contractID == "" || tc.ContractID == contractID {
			out = append(out, tc)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) generate(w http.ResponseWriter, r *http.Request) {
	res, err := s.engine.Generate(r.PathValue("contractId"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) markManual(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title      string   `json:"title"`
		Assertions []string `json:"assertions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.engine.MarkManual(r.PathValue("id"), body.Title, body.Assertions); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) coverage(w http.ResponseWriter, r *http.Request) {
	s.engine.Store.Lock()
	out := []gen.ContractCoverage{}
	for _, c := range s.engine.Store.Contracts {
		out = append(out, gen.Coverage(s.engine.Store, c, s.engine.DedupedLastRun[c.ID]))
	}
	s.engine.Store.Unlock()
	writeJSON(w, http.StatusOK, out)
}

type errMissing string

func (e errMissing) Error() string { return "missing required fields: " + string(e) }
