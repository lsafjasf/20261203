package httpapi

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"example.com/codexplain/internal/service"
)

//go:embed web/*
var webFiles embed.FS

type Server struct {
	service *service.Service
	logger  *slog.Logger
}

func New(svc *service.Service, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{service: svc, logger: logger}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/dashboard", s.dashboard)
	mux.HandleFunc("GET /api/state", s.state)
	mux.HandleFunc("GET /api/symbols/{id}", s.symbol)
	mux.HandleFunc("POST /api/symbols/{id}/explain", s.explain)
	mux.HandleFunc("POST /api/symbols/{id}/notes", s.addNote)
	mux.HandleFunc("DELETE /api/symbols/{id}/notes/{noteID}", s.deleteNote)
	mux.HandleFunc("POST /api/symbols/{id}/rollback", s.rollback)
	mux.HandleFunc("POST /api/reindex", s.reindex)
	mux.HandleFunc("POST /api/regenerate-affected", s.regenerateAffected)
	mux.HandleFunc("POST /api/dependencies/upgrade", s.upgradeDependency)
	mux.HandleFunc("GET /api/events", s.events)
	mux.HandleFunc("GET /", s.index)
	static, err := fs.Sub(webFiles, "web")
	if err == nil {
		mux.Handle("GET /styles.css", http.FileServer(http.FS(static)))
		mux.Handle("GET /app.js", http.FileServer(http.FS(static)))
	}
	return s.withHeaders(mux)
}

func (s *Server) withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data:; script-src 'self'; style-src 'self'; "+
				"connect-src 'self'; base-uri 'none'; frame-ancestors 'none'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(webFiles, "web/index.html")
	if err != nil {
		http.Error(w, "page unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "time": time.Now().UTC(), "service": "codexplain",
	})
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.service.Dashboard())
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.service.StateJSON())
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.service.Dashboard().Events)
}

func (s *Server) symbol(w http.ResponseWriter, r *http.Request) {
	view, err := s.service.Symbol(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) explain(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Force  bool   `json:"force"`
		Reason string `json:"reason"`
	}
	_ = decodeOptionalJSON(r, &body)
	explanation, hit, err := s.service.Generate(r.PathValue("id"), body.Force, body.Reason)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, service.ErrSymbolNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"explanation": explanation, "cacheHit": hit,
	})
}

func (s *Server) addNote(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text   string `json:"text"`
		Author string `json:"author"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	explanation, err := s.service.AddManualNote(r.PathValue("id"), body.Text, body.Author)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, service.ErrSymbolNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusCreated, explanation)
}

func (s *Server) deleteNote(w http.ResponseWriter, r *http.Request) {
	explanation, err := s.service.DeleteManualNote(r.PathValue("id"), r.PathValue("noteID"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, explanation)
}

func (s *Server) rollback(w http.ResponseWriter, r *http.Request) {
	explanation, err := s.service.Rollback(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, explanation)
}

func (s *Server) reindex(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.Reindex()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) regenerateAffected(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.RegenerateAffected()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"regenerated": result, "dashboard": s.service.Dashboard(),
	})
}

func (s *Server) upgradeDependency(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, err := s.service.UpgradeDependency(body.Name, body.Version)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"impact": result, "dashboard": s.service.Dashboard(),
	})
}

func decodeJSON(r *http.Request, value any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func decodeOptionalJSON(r *http.Request, value any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := decoder.Decode(value); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(status)
	_, _ = w.Write(append(data, '\n'))
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSONNoLoop(w, status, map[string]string{"error": err.Error()})
}

func writeJSONNoLoop(w http.ResponseWriter, status int, value any) {
	data, _ := json.Marshal(value)
	w.WriteHeader(status)
	_, _ = w.Write(append(data, '\n'))
}
