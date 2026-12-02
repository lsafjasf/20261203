package main

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Server struct {
	service *Service
	schema  *SchemaIndex
	web     fs.FS
	logger  *log.Logger
}

func NewServer(service *Service, schema *SchemaIndex, web fs.FS, logger *log.Logger) http.Handler {
	server := &Server{service: service, schema: schema, web: web, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", server.health)
	mux.HandleFunc("GET /api/schema", server.schemaHandler)
	mux.HandleFunc("POST /api/drafts", server.createDraft)
	mux.HandleFunc("GET /api/drafts", server.listDrafts)
	mux.HandleFunc("GET /api/drafts/{id}", server.getDraft)
	mux.HandleFunc("GET /api/drafts/{id}/pages/{page}", server.getPage)
	mux.HandleFunc("POST /api/drafts/{id}/save", server.savePage)
	mux.HandleFunc("POST /api/drafts/{id}/pages/{page}/confirm", server.confirmPage)
	mux.HandleFunc("POST /api/drafts/{id}/sources/refresh", server.refreshSources)
	mux.HandleFunc("GET /api/drafts/{id}/sources", server.getSources)
	mux.HandleFunc("GET /api/drafts/{id}/history", server.history)
	mux.HandleFunc("GET /api/drafts/{id}/history/{version}", server.snapshot)
	mux.HandleFunc("GET /api/drafts/{id}/prefill", server.prefill)
	mux.HandleFunc("POST /api/drafts/{id}/submit", server.submit)
	mux.HandleFunc("GET /api/drafts/{id}/approval", server.approval)
	mux.HandleFunc("POST /api/drafts/{id}/approval/decision", server.decide)
	fileServer := http.FileServer(http.FS(web))
	mux.Handle("/", fileServer)
	return server.withSecurity(mux)
}

func (s *Server) withSecurity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) schemaHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.schema.Schema)
}

func (s *Server) createDraft(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ID        string `json:"id"`
		Applicant string `json:"applicant"`
		Actor     string `json:"actor"`
		Seed      *bool  `json:"seed"`
	}
	if err := decodeJSON(r, &request); err != nil {
		s.writeError(w, err)
		return
	}
	seed := true
	if request.Seed != nil {
		seed = *request.Seed
	}
	draft, err := s.service.CreateDraft(request.ID, request.Applicant, request.Actor, seed)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"draftId":   draft.ID,
		"revision":  draft.Revision,
		"createdAt": draft.CreatedAt,
	})
}

func (s *Server) listDrafts(w http.ResponseWriter, _ *http.Request) {
	drafts, err := s.service.ListDrafts()
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drafts": drafts})
}

func (s *Server) getDraft(w http.ResponseWriter, r *http.Request) {
	overview, err := s.service.GetOverview(r.PathValue("id"))
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, overview)
}

func (s *Server) getPage(w http.ResponseWriter, r *http.Request) {
	page, err := s.service.GetPage(r.PathValue("id"), r.PathValue("page"), queryBool(r, "revealSensitive"))
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) savePage(w http.ResponseWriter, r *http.Request) {
	var request SavePageRequest
	if err := decodeJSON(r, &request); err != nil {
		s.writeError(w, err)
		return
	}
	result, err := s.service.SavePage(r.PathValue("id"), request)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) confirmPage(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Actor     string `json:"actor"`
		Confirmed *bool  `json:"confirmed"`
	}
	if err := decodeJSON(r, &request); err != nil {
		s.writeError(w, err)
		return
	}
	confirmed := true
	if request.Confirmed != nil {
		confirmed = *request.Confirmed
	}
	result, err := s.service.ConfirmPage(r.PathValue("id"), r.PathValue("page"), request.Actor, confirmed)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) refreshSources(w http.ResponseWriter, r *http.Request) {
	var request SourceRefreshRequest
	if err := decodeJSON(r, &request); err != nil {
		s.writeError(w, err)
		return
	}
	result, err := s.service.RefreshSources(r.PathValue("id"), request)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) getSources(w http.ResponseWriter, r *http.Request) {
	sources, err := s.service.Sources(r.PathValue("id"))
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sources)
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	entries, err := s.service.History(r.PathValue("id"))
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": entries})
}

func (s *Server) snapshot(w http.ResponseWriter, r *http.Request) {
	version, err := parseVersion(r.PathValue("version"))
	if err != nil {
		s.writeError(w, badInput("版本号无效"))
		return
	}
	view, err := s.service.Snapshot(r.PathValue("id"), version)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) prefill(w http.ResponseWriter, r *http.Request) {
	page := r.URL.Query().Get("page")
	if page == "" {
		s.writeError(w, badInput("缺少 page 参数"))
		return
	}
	result, err := s.service.Prefill(r.PathValue("id"), page, queryBool(r, "revealSensitive"))
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) submit(w http.ResponseWriter, r *http.Request) {
	var request SubmitRequest
	if err := decodeJSON(r, &request); err != nil {
		s.writeError(w, err)
		return
	}
	result, err := s.service.Submit(r.PathValue("id"), request)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) approval(w http.ResponseWriter, r *http.Request) {
	approval, err := s.service.Approval(r.PathValue("id"))
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, approval)
}

func (s *Server) decide(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
		Actor    string `json:"actor"`
	}
	if err := decodeJSON(r, &request); err != nil {
		s.writeError(w, err)
		return
	}
	approval, err := s.service.Decide(r.PathValue("id"), request.Decision, request.Note, request.Actor)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, approval)
}

func decodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return badInput("请求体不能为空")
	}
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := decoder.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return badInput("请求体不能为空")
		}
		return badInput("JSON 请求体无效")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return badInput("请求体只能包含一个 JSON 对象")
	}
	return nil
}

func queryBool(r *http.Request, key string) bool {
	value := r.URL.Query().Get(key)
	parsed, err := strconv.ParseBool(value)
	return err == nil && parsed
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(value)
}

func (s *Server) writeError(w http.ResponseWriter, err error) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(appErr.Status)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"code":    appErr.Code,
				"message": appErr.Message,
				"details": appErr.Details,
			},
		})
		return
	}
	if errors.Is(err, ErrDraftNotFound) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
			"code": "draft_not_found", "message": "草稿不存在",
		}})
		return
	}
	s.logger.Printf("request failed: %v", err)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
		"code": "internal_error", "message": "服务暂时不可用",
	}})
}

func runServer(address string, handler http.Handler, logger *log.Logger) error {
	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	logger.Printf("application assistant listening on http://%s", address)
	return server.ListenAndServe()
}
