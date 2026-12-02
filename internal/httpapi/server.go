package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"chartadvisor/internal/app"
	webassets "chartadvisor/web"
)

type Server struct {
	Service *app.Service
}

func New(service *app.Service) http.Handler {
	server := &Server{Service: service}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", server.health)
	mux.HandleFunc("GET /api/meta", server.meta)
	mux.HandleFunc("GET /api/catalog", server.catalog)
	mux.HandleFunc("POST /api/recommendations", server.generate)
	mux.HandleFunc("GET /api/recommendations", server.listRecommendations)
	mux.HandleFunc("GET /api/recommendations/{id}", server.getRecommendation)
	mux.HandleFunc("GET /api/history", server.history)
	mux.HandleFunc("GET /api/compare", server.compare)
	mux.HandleFunc("POST /api/datasets/{id}/refresh", server.refreshDataset)
	mux.HandleFunc("POST /api/dimensions/{id}/hierarchy", server.updateDimension)
	mux.HandleFunc("POST /api/goals/{id}", server.updateGoal)
	mux.HandleFunc("GET /api/locks", server.listLocks)
	mux.HandleFunc("POST /api/locks", server.createLock)
	mux.HandleFunc("DELETE /api/locks/{id}", server.releaseLock)
	mux.HandleFunc("GET /api/events", server.events)
	mux.Handle("GET /", http.FileServerFS(webassets.FS))
	return securityHeaders(logging(mux))
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok", "time": time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) meta(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Service.Meta())
}

func (s *Server) catalog(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Service.Catalog.Response())
}

func (s *Server) generate(w http.ResponseWriter, r *http.Request) {
	var request app.GenerateRequest
	if err := decodeJSON(w, r, &request, false); err != nil {
		writeAppError(w, err)
		return
	}
	recommendation, err := s.Service.Generate(request)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, recommendation)
}

func (s *Server) listRecommendations(w http.ResponseWriter, r *http.Request) {
	filter := app.RecommendationFilter{
		DatasetID:   r.URL.Query().Get("datasetID"),
		DimensionID: r.URL.Query().Get("dimensionID"),
		GoalID:      r.URL.Query().Get("goalID"),
		Status:      r.URL.Query().Get("status"),
		LogicalKey:  r.URL.Query().Get("logicalKey"),
	}
	items := s.Service.ListRecommendations(filter)
	writeJSON(w, http.StatusOK, map[string]any{"recommendations": items, "count": len(items)})
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	filter := app.RecommendationFilter{
		DatasetID:   r.URL.Query().Get("datasetID"),
		DimensionID: r.URL.Query().Get("dimensionID"),
		GoalID:      r.URL.Query().Get("goalID"),
		Status:      r.URL.Query().Get("status"),
		LogicalKey:  r.URL.Query().Get("logicalKey"),
	}
	items := s.Service.ListFullRecommendations(filter)
	writeJSON(w, http.StatusOK, map[string]any{"recommendations": items, "count": len(items)})
}

func (s *Server) getRecommendation(w http.ResponseWriter, r *http.Request) {
	recommendation, err := s.Service.GetRecommendation(r.PathValue("id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, recommendation)
}

func (s *Server) compare(w http.ResponseWriter, r *http.Request) {
	a, b := r.URL.Query().Get("a"), r.URL.Query().Get("b")
	if a == "" || b == "" {
		writeAppError(w, app.BadRequest("compare_ids_required", "需要 a 与 b 两个建议 ID"))
		return
	}
	comparison, err := s.Service.Compare(a, b)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, comparison)
}

func (s *Server) refreshDataset(w http.ResponseWriter, r *http.Request) {
	var request app.RefreshRequest
	if err := decodeJSON(w, r, &request, true); err != nil {
		writeAppError(w, err)
		return
	}
	report, err := s.Service.RefreshDataset(r.PathValue("id"), request)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) updateDimension(w http.ResponseWriter, r *http.Request) {
	var request app.DimensionUpdateRequest
	if err := decodeJSON(w, r, &request, false); err != nil {
		writeAppError(w, err)
		return
	}
	report, err := s.Service.UpdateDimension(r.PathValue("id"), request)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) updateGoal(w http.ResponseWriter, r *http.Request) {
	var request app.GoalUpdateRequest
	if err := decodeJSON(w, r, &request, false); err != nil {
		writeAppError(w, err)
		return
	}
	report, err := s.Service.UpdateGoal(r.PathValue("id"), request)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) listLocks(w http.ResponseWriter, _ *http.Request) {
	items := s.Service.ListLocks()
	writeJSON(w, http.StatusOK, map[string]any{"locks": items, "count": len(items)})
}

func (s *Server) createLock(w http.ResponseWriter, r *http.Request) {
	var request app.LockRequest
	if err := decodeJSON(w, r, &request, false); err != nil {
		writeAppError(w, err)
		return
	}
	lock, err := s.Service.Lock(request)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, lock)
}

func (s *Server) releaseLock(w http.ResponseWriter, r *http.Request) {
	lock, err := s.Service.ReleaseLock(r.PathValue("id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lock)
}

func (s *Server) events(w http.ResponseWriter, _ *http.Request) {
	items := s.Service.ListEvents()
	writeJSON(w, http.StatusOK, map[string]any{"events": items, "count": len(items)})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any, allowEmpty bool) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(target)
	if err == nil {
		if decoder.More() {
			return app.BadRequest("invalid_json", "请求体只能包含一个 JSON 对象")
		}
		return nil
	}
	if errors.Is(err, io.EOF) && allowEmpty {
		return nil
	}
	return app.BadRequest("invalid_json", "无法解析请求体: %v", err)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
}

func writeAppError(w http.ResponseWriter, err error) {
	var appErr *app.AppError
	if errors.As(err, &appErr) {
		writeJSON(w, appErr.Status, map[string]string{"code": appErr.Code, "message": appErr.Message})
		return
	}
	slog.Error("api failure", "error", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{
		"code": "internal_error", "message": "服务内部错误",
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, r)
		slog.Debug("request", "method", r.Method, "path", r.URL.Path, "duration", time.Since(started))
	})
}
