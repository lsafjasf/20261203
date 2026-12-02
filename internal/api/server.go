package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/lsafjasf/auditserver/internal/mask"
	"github.com/lsafjasf/auditserver/internal/service"
)

type Server struct {
	svc *service.Service
	mux *http.ServeMux
}

func New(svc *service.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

// role 从请求头读取调用方角色，默认 reviewer。
func role(r *http.Request) string {
	switch r.Header.Get("X-Role") {
	case "admin", "reviewer", "applicant":
		return r.Header.Get("X-Role")
	default:
		return "reviewer"
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// mapServiceError 把业务错误映射为合适的 HTTP 状态码。
func mapServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrVersionConflict):
		writeError(w, http.StatusConflict, err)
	case errors.Is(err, service.ErrNotFound):
		writeError(w, http.StatusNotFound, err)
	case errors.Is(err, service.ErrFieldConfirmed), errors.Is(err, service.ErrFieldNotFound):
		writeError(w, http.StatusUnprocessableEntity, err)
	default:
		writeError(w, http.StatusBadRequest, err)
	}
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/applications", s.listApplications)
	s.mux.HandleFunc("GET /api/applications/{id}", s.getApplication)
	s.mux.HandleFunc("GET /api/applications/{id}/insights", s.getInsights)
	s.mux.HandleFunc("POST /api/applications/{id}/confirm", s.confirmField)
	s.mux.HandleFunc("POST /api/applications/{id}/decision", s.submitDecision)
	s.mux.HandleFunc("POST /api/applications/{id}/supplement", s.supplement)
	s.mux.HandleFunc("GET /api/materials", s.listMaterials)
	s.mux.HandleFunc("POST /api/materials/withdraw", s.withdraw)
	s.mux.HandleFunc("GET /api/meta/fields", s.fieldMeta)
}

// fieldMeta 向前端提供字段标签与隐私级别，用于逐项对照展示。
func (s *Server) fieldMeta(w http.ResponseWriter, r *http.Request) {
	keys := []string{"name", "phone", "id_card", "email", "company",
		"activity_level", "emergency_phone", "address", "dietary"}
	out := make([]map[string]string, 0, len(keys))
	for _, k := range keys {
		meta := mask.Meta(k)
		out = append(out, map[string]string{
			"key": k, "label": meta.Label, "privacy": string(meta.Privacy),
		})
	}
	writeJSON(w, http.StatusOK, out)
}
