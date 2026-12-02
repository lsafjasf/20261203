package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"diagnosticcase/internal/diag"
)

type Server struct {
	service    *diag.Service
	store      *diag.Store
	assets     fs.FS
	sourceRoot string
}

func New(service *diag.Service, store *diag.Store, assets fs.FS, sourceRoot string) *Server {
	return &Server{service: service, store: store, assets: assets, sourceRoot: sourceRoot}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.serveIndex)
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServerFS(s.assets)))
	mux.HandleFunc("GET /favicon.svg", s.serveFavicon)
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/meta", s.meta)
	mux.HandleFunc("PUT /api/code", s.updateCode)
	mux.HandleFunc("GET /api/cases", s.listCases)
	mux.HandleFunc("POST /api/cases", s.createCase)
	mux.HandleFunc("GET /api/cases/{id}", s.getCase)
	mux.HandleFunc("GET /api/cases/{id}/download", s.downloadCase)
	mux.HandleFunc("POST /api/cases/{id}/attempts", s.addAttempt)
	mux.HandleFunc("POST /api/cases/{id}/evidence", s.addEvidence)
	mux.HandleFunc("PATCH /api/cases/{id}/repair", s.updateRepair)
	mux.HandleFunc("POST /api/cases/{id}/reanalyze", s.reanalyze)
	return securityHeaders(mux)
}

func (s *Server) serveIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	payload, err := fs.ReadFile(s.assets, "index.html")
	if err != nil {
		http.Error(w, "diagnostic page unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(payload)
}

func (s *Server) serveFavicon(w http.ResponseWriter, r *http.Request) {
	payload, err := fs.ReadFile(s.assets, "favicon.svg")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write(payload)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"alignmentEngine": diag.AlignmentEngine,
	})
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"targetGoVersion":    "1.24",
		"alignmentEngine":    diag.AlignmentEngine,
		"currentCode":        s.service.CurrentCode(),
		"defaultEnvironment": s.service.DefaultEnvironment(),
		"sourceRoot":         s.sourceRoot,
		"dataDirectory":      s.store.Dir(),
		"analyzer":           "local-mock",
	})
}

func (s *Server) updateCode(w http.ResponseWriter, r *http.Request) {
	var input diag.CodeUpdateInput
	if !decode(w, r, &input) {
		return
	}
	code, err := s.service.SetCode(input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"currentCode": code})
}

func (s *Server) listCases(w http.ResponseWriter, r *http.Request) {
	cases, err := s.service.List()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cases": cases, "count": len(cases)})
}

func (s *Server) createCase(w http.ResponseWriter, r *http.Request) {
	var input diag.ErrorReport
	if !decode(w, r, &input) {
		return
	}
	item, err := s.service.Ingest(input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) getCase(w http.ResponseWriter, r *http.Request) {
	item, err := s.service.Get(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) downloadCase(w http.ResponseWriter, r *http.Request) {
	item, err := s.service.Get(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.json"`, item.ID))
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(item)
}

func (s *Server) addAttempt(w http.ResponseWriter, r *http.Request) {
	var input diag.AttemptInput
	if !decode(w, r, &input) {
		return
	}
	item, err := s.service.AddAttempt(r.PathValue("id"), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) addEvidence(w http.ResponseWriter, r *http.Request) {
	var input diag.AddEvidenceInput
	if !decode(w, r, &input) {
		return
	}
	item, err := s.service.AddEvidence(r.PathValue("id"), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) updateRepair(w http.ResponseWriter, r *http.Request) {
	var input diag.RepairInput
	if !decode(w, r, &input) {
		return
	}
	item, err := s.service.UpdateRepair(r.PathValue("id"), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) reanalyze(w http.ResponseWriter, r *http.Request) {
	var input diag.ReanalyzeInput
	if r.ContentLength != 0 {
		if !decode(w, r, &input) {
			return
		}
	}
	item, err := s.service.Reanalyze(r.PathValue("id"), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return false
	}
	return true
}

func writeServiceError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, diag.ErrNotFound):
		status = http.StatusNotFound
	case strings.Contains(err.Error(), "required"),
		strings.Contains(err.Error(), "must be"),
		strings.Contains(err.Error(), "cannot"),
		strings.Contains(err.Error(), "not found"),
		strings.Contains(err.Error(), "invalid"):
		status = http.StatusBadRequest
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self'")
		next.ServeHTTP(w, r)
	})
}
