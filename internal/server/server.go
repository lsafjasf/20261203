package server

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"

	"apidiff/internal/registry"
	"apidiff/internal/scan"
	"apidiff/mock"
)

//go:embed web/*
var webFS embed.FS

type Server struct {
	store      *registry.Store
	interfaces []mock.Interface
	mux        *http.ServeMux
}

func New(store *registry.Store, interfaces []mock.Interface) *Server {
	s := &Server{store: store, interfaces: interfaces, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("POST /api/scan", s.handleScan)
	s.mux.HandleFunc("GET /api/registry", s.handleRegistry)
	s.mux.HandleFunc("POST /api/callers", s.handleRegister)
	s.mux.HandleFunc("POST /api/callers/upgrade", s.handleUpgrade)
	s.mux.HandleFunc("POST /api/judgments", s.handleJudgment)
	s.mux.HandleFunc("POST /api/lifecycle", s.handleLifecycle)
	s.mux.HandleFunc("GET /api/mock", s.handleMock)

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /", http.FileServerFS(static))
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	res, err := scan.Run(s.interfaces, s.store)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMock(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"versions": s.interfaces,
		"known":    scan.KnownVersions(s.interfaces),
	})
}

func (s *Server) handleRegistry(w http.ResponseWriter, r *http.Request) {
	reg, err := s.store.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, BuildView(reg, s.interfaces))
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var in registry.RegisterInput
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	reg, err := s.store.RegisterCaller(in, scan.KnownVersions(s.interfaces))
	if err != nil {
		s.writeRegistryError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, BuildView(reg, s.interfaces))
}

func (s *Server) handleUpgrade(w http.ResponseWriter, r *http.Request) {
	var in registry.UpgradeInput
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	reg, result, err := s.store.UpgradeCaller(in)
	if err != nil {
		s.writeRegistryError(w, err)
		return
	}
	view := BuildView(reg, s.interfaces)
	view.Upgrade = result
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleJudgment(w http.ResponseWriter, r *http.Request) {
	var in registry.JudgmentInput
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	reg, err := s.store.ApplyJudgment(in)
	if err != nil {
		s.writeRegistryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, BuildView(reg, s.interfaces))
}

func (s *Server) handleLifecycle(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Fingerprint string `json:"fingerprint"`
		Lifecycle   string `json:"lifecycle"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	reg, err := s.store.UpdateLifecycle(in.Fingerprint, in.Lifecycle)
	if err != nil {
		s.writeRegistryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, BuildView(reg, s.interfaces))
}

func (s *Server) writeRegistryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, registry.ErrConflict), errors.Is(err, registry.ErrAlreadyRegistered):
		writeError(w, http.StatusConflict, err)
	case errors.Is(err, registry.ErrUnknownCaller), errors.Is(err, registry.ErrUnknownChange):
		writeError(w, http.StatusNotFound, err)
	case errors.Is(err, registry.ErrBadVersion), errors.Is(err, registry.ErrDowngrade):
		writeError(w, http.StatusUnprocessableEntity, err)
	default:
		writeError(w, http.StatusBadRequest, err)
	}
}

func decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
