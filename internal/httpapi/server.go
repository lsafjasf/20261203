package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"specdiff/internal/apperr"
	"specdiff/internal/service"
)

type Server struct {
	service *service.Service
	mux     *http.ServeMux
	logger  *slog.Logger
}

func New(svc *service.Service, assets http.FileSystem, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	server := &Server{
		service: svc,
		mux:     http.NewServeMux(),
		logger:  logger,
	}
	server.routes(assets)
	return server.middleware(server.mux)
}

func (s *Server) routes(assets http.FileSystem) {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/bootstrap", s.handleBootstrap)
	s.mux.HandleFunc("POST /api/compare", s.handleCompare)
	s.mux.HandleFunc("POST /api/conclusions", s.handleCreateConclusion)
	s.mux.HandleFunc("GET /api/conclusions", s.handleConclusions)
	s.mux.HandleFunc("POST /api/conflicts", s.handleCreateConflict)
	s.mux.HandleFunc("GET /api/conflicts", s.handleConflicts)
	s.mux.HandleFunc("POST /api/conflicts/{id}/resolve", s.handleResolveConflict)
	s.mux.HandleFunc("POST /api/baselines/{id}/regenerate", s.handleRegenerateBaseline)
	s.mux.HandleFunc("PUT /api/baselines/{id}", s.handleUpdateBaseline)
	s.mux.HandleFunc("POST /api/specs/update", s.handleUpdateSpec)
	s.mux.HandleFunc("POST /api/specs/rollback", s.handleRollbackSpec)
	s.mux.HandleFunc("GET /api/history", s.handleHistory)
	if assets != nil {
		s.mux.Handle("GET /", http.FileServer(assets))
	}
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("http panic", "path", r.URL.Path, "panic", recovered)
				writeError(w, http.StatusInternalServerError, "internal_error", "服务内部错误")
			}
			s.logger.Info("http request", "method", r.Method, "path", r.URL.Path, "duration", time.Since(start).String())
		}()
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeData(w, http.StatusOK, map[string]any{
		"status": "ok",
		"source": "local-mock",
	})
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	writeData(w, http.StatusOK, s.service.Bootstrap())
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	var req service.CompareRequest
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	result, err := s.service.Compare(req)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, result)
}

func (s *Server) handleCreateConclusion(w http.ResponseWriter, r *http.Request) {
	var req service.ConclusionRequest
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	conclusion, err := s.service.CreateConclusion(req)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusCreated, conclusion)
}

func (s *Server) handleConclusions(w http.ResponseWriter, r *http.Request) {
	writeData(w, http.StatusOK, s.service.Conclusions())
}

func (s *Server) handleCreateConflict(w http.ResponseWriter, r *http.Request) {
	var req service.ConflictRequest
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	conflict, err := s.service.CreateConflict(req)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusCreated, conflict)
}

func (s *Server) handleConflicts(w http.ResponseWriter, r *http.Request) {
	writeData(w, http.StatusOK, s.service.Conflicts())
}

func (s *Server) handleResolveConflict(w http.ResponseWriter, r *http.Request) {
	conflict, err := s.service.ResolveConflict(r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, conflict)
}

func (s *Server) handleRegenerateBaseline(w http.ResponseWriter, r *http.Request) {
	var req service.RegenerateBaselineRequest
	if err := decodeJSON(r, &req, true); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	result, err := s.service.RegenerateBaseline(r.PathValue("id"), req)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, result)
}

func (s *Server) handleUpdateBaseline(w http.ResponseWriter, r *http.Request) {
	var req service.BaselineUpdateRequest
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	baseline, err := s.service.UpdateBaseline(r.PathValue("id"), req)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, baseline)
}

func (s *Server) handleUpdateSpec(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.UpdateSpec()
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, result)
}

func (s *Server) handleRollbackSpec(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.RollbackSpec()
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, result)
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	productID := r.URL.Query().Get("productId")
	baselineID := r.URL.Query().Get("baselineId")
	writeData(w, http.StatusOK, s.service.History(productID, baselineID))
}

func (s *Server) writeServiceError(w http.ResponseWriter, err error) {
	var typed *apperr.Error
	if !errors.As(err, &typed) {
		s.logger.Error("service error", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务内部错误")
		return
	}
	status := http.StatusBadRequest
	switch typed.Code {
	case "mixed_versions", "spec_boundary":
		status = http.StatusConflict
	case "baseline_version_unavailable":
		status = http.StatusUnprocessableEntity
	case "invalid_baseline", "invalid_product", "invalid_spec", "conflict_not_found", "invalid_snapshot":
		status = http.StatusNotFound
	}
	writeError(w, status, typed.Code, typed.Message)
}

func decodeJSON(r *http.Request, target any, optional bool) error {
	if r.Body == nil {
		if optional {
			return nil
		}
		return io.ErrUnexpectedEOF
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := decoder.Decode(target); err != nil {
		if optional && errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	if decoder.More() {
		return errors.New("请求体只能包含一个 JSON 对象")
	}
	return nil
}

type apiEnvelope struct {
	Data any `json:"data"`
}

type apiErrorEnvelope struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeData(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(apiEnvelope{Data: data})
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(apiErrorEnvelope{Error: apiError{Code: code, Message: message}})
}
