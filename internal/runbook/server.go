package runbook

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
)

// Server 提供运行手册 HTTP API 与静态页面。
type Server struct {
	store  *Store
	mock   *Mock
	engine *Engine
	webDir string
	mux    *http.ServeMux
}

func NewServer(store *Store, mock *Mock, webDir string) *Server {
	s := &Server{
		store:  store,
		mock:   mock,
		engine: NewEngine(store, mock),
		webDir: webDir,
		mux:    http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/runbook", s.handleRunbook)
	s.mux.HandleFunc("GET /api/service", s.handleService)
	s.mux.HandleFunc("POST /api/service/version", s.handleVersionChange)
	s.mux.HandleFunc("GET /api/status", s.handleStatus)
	s.mux.HandleFunc("GET /api/release/check", s.handleReleaseCheck)
	s.mux.HandleFunc("POST /api/replacements", s.handleReplacement)
	s.mux.HandleFunc("GET /api/mock/checks", s.handleMockChecks)
	s.mux.HandleFunc("GET /api/mock/incidents", s.handleMockIncidents)
	s.mux.Handle("GET /", http.FileServer(http.Dir(s.webDir)))
}

func (s *Server) handleRunbook(w http.ResponseWriter, r *http.Request) {
	rb, err := s.store.LoadRunbook()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, rb)
}

func (s *Server) handleService(w http.ResponseWriter, r *http.Request) {
	svc, err := s.store.LoadService()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, svc)
}

// handleVersionChange 服务版本变化：保存新版本并重新验证步骤有效性。
func (s *Server) handleVersionChange(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Version == "" {
		writeErr(w, http.StatusBadRequest, errors.New("请求体需包含 version"))
		return
	}
	svc, err := s.store.LoadService()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	svc.Version = req.Version
	if err := s.store.SaveService(svc); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	rb, err := s.store.LoadRunbook()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	st, err := s.engine.RevalidateForVersion(rb, svc.Version)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// handleStatus 返回手册校验报告与阻断状态。
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	rb, err := s.store.LoadRunbook()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	svc, err := s.store.LoadService()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	rep, err := s.engine.Validate(rb, svc.Version)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	st, err := s.store.LoadBlockState()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	rep.InvalidSteps = st.InvalidSteps
	rep.Blocked = st.Blocked
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleReleaseCheck(w http.ResponseWriter, r *http.Request) {
	allowed, reasons, err := s.engine.ReleaseAllowed()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"allowed": allowed,
		"reasons": reasons,
	})
}

func (s *Server) handleReplacement(w http.ResponseWriter, r *http.Request) {
	var rep Replacement
	if err := json.NewDecoder(r.Body).Decode(&rep); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if rep.StepID == "" || rep.NewCommand.Name == "" || rep.Operator == "" {
		writeErr(w, http.StatusBadRequest, errors.New("stepId、newCommand.name、operator 不能为空"))
		return
	}
	st, err := s.engine.ApplyReplacement(rep)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleMockChecks(w http.ResponseWriter, r *http.Request) {
	checks, err := s.mock.Checks()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, checks)
}

func (s *Server) handleMockIncidents(w http.ResponseWriter, r *http.Request) {
	hints, err := s.mock.Incidents()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, hints)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("写响应失败: %v", err)
	}
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}
