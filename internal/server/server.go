// Package server 用 Go 标准库 net/http 暴露指标问答 API 与原生 HTML/JS 页面。
package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"metricqa/internal/domain"
	"metricqa/internal/store"
)

type Server struct {
	store  *store.Store
	webDir string
	mux    *http.ServeMux
	seq    atomic.Uint64
}

func New(st *store.Store, webDir string) *Server {
	s := &Server{store: st, webDir: webDir, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/metrics", s.auth(domain.PermRead, s.listMetrics))
	s.mux.HandleFunc("POST /api/ask", s.auth(domain.PermRead, s.ask))
	s.mux.HandleFunc("POST /api/caliber", s.auth(domain.PermRead, s.caliber))
	s.mux.HandleFunc("GET /api/history", s.auth(domain.PermRead, s.history))
	s.mux.HandleFunc("POST /api/admin/rollback", s.auth(domain.PermAdmin, s.rollback))
	s.mux.HandleFunc("POST /api/admin/owner", s.auth(domain.PermAdmin, s.changeOwner))
	s.mux.HandleFunc("POST /api/admin/recalc", s.auth(domain.PermAdmin, s.recalc))
	s.mux.Handle("/", http.FileServer(http.Dir(s.webDir)))
}

type ctxKey string

const userKey ctxKey = "user"

func (s *Server) auth(required string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "" {
			token = r.Header.Get("X-Auth-Token")
		}
		user, err := s.store.Authenticate(token)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err)
			return
		}
		if !hasPerm(user, required) {
			writeError(w, http.StatusForbidden, errors.New("权限不足，需要 "+required))
			return
		}
		r = r.WithContext(setUser(r.Context(), user))
		next(w, r)
	}
}

func hasPerm(user *domain.User, perm string) bool {
	for _, p := range user.Permissions {
		if p == perm {
			return true
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	return nil
}

func fieldFrom(metricID string, v *domain.MetricVersion, field, value string) domain.FieldSource {
	src := v.Sources[field]
	if src.System == "" {
		src = domain.Source{
			System: "metric-catalog", RecordID: metricID + "#" + v.ID + "#" + field,
			VersionID: v.ID, Hash: domain.ContentHash(value), FetchedAt: time.Now().UTC().Format(time.RFC3339),
		}
	}
	return domain.FieldSource{Value: value, Source: src}
}
