package mock

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"

	"mockcontract/internal/contract"
	"mockcontract/internal/store"
)

// Server is a standard-library-only mock server. All samples and error
// descriptions are served from local JSON files under the store.
type Server struct {
	contract *contract.Contract
	store    *store.Store
	state    *store.State
	mux      *http.ServeMux
}

func NewServer(c *contract.Contract, st *store.Store) (*Server, error) {
	state, err := st.LoadState()
	if err != nil {
		return nil, err
	}
	srv := &Server{contract: c, store: st, state: state, mux: http.NewServeMux()}
	srv.routes()
	return srv, nil
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir(s.store.WebRoot()))))
	s.mux.HandleFunc("GET /preview", func(w http.ResponseWriter, req *http.Request) {
		http.ServeFile(w, req, filepath.Join(s.store.WebRoot(), "index.html"))
	})
	s.mux.HandleFunc("GET /mock/errors", s.handleErrors)
	s.mux.HandleFunc("GET /mock/fixtures", s.handleFixtures)
	s.mux.HandleFunc("GET /mock/fixture", s.handleFixture)
	s.mux.HandleFunc("GET /mock/snapshots", s.handleSnapshots)
	s.mux.HandleFunc("GET /mock/contract", s.handleContract)
	s.mux.HandleFunc("GET /mock/state", s.handleState)

	for _, res := range s.contract.Resources {
		res := res
		s.mux.HandleFunc(res.Method+" "+res.Path, func(w http.ResponseWriter, req *http.Request) {
			s.handleMockResource(w, req, res)
		})
	}
}

func (s *Server) handleMockResource(w http.ResponseWriter, req *http.Request, res contract.Resource) {
	requested := res.Responses[0].Status
	if q := req.URL.Query().Get("status"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_status", "status query parameter must be a number")
			return
		}
		requested = n
	}
	_, resp := s.contract.FindResponse(res.Method, res.Path, requested)
	if resp == nil {
		writeError(w, http.StatusBadRequest, "unknown_status",
			"no response bound to status "+strconv.Itoa(requested))
		return
	}
	id := res.Method + " " + res.Path + " -> " + strconv.Itoa(requested)
	fixture, _, err := s.store.ReadFixture(id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "fixture_unavailable",
			"run sync to generate the fixture: "+err.Error())
		return
	}
	writeJSONStatus(w, requested, fixture.Body)
}

func (s *Server) handleErrors(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.contract.Errors)
}

func (s *Server) handleFixtures(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.state.Entries)
}

func (s *Server) handleFixture(w http.ResponseWriter, req *http.Request) {
	id := req.URL.Query().Get("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing_id", "id query parameter is required")
		return
	}
	fixture, entry, err := s.store.ReadFixture(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entry": entry, "fixture": fixture})
}

func (s *Server) handleSnapshots(w http.ResponseWriter, req *http.Request) {
	id := req.URL.Query().Get("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing_id", "id query parameter is required")
		return
	}
	files, err := s.store.SnapshotFiles(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "snapshot_error", err.Error())
		return
	}
	snapshots := make([]store.Snapshot, 0, len(files))
	for _, f := range files {
		snap, err := s.store.ReadSnapshot(f)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "snapshot_error", err.Error())
			return
		}
		snapshots = append(snapshots, snap)
	}
	writeJSON(w, http.StatusOK, snapshots)
}

func (s *Server) handleContract(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.contract)
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.state)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSONStatus(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	writeJSONStatus(w, status, v)
}

func writeJSONStatus(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
