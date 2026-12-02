// Package api 提供 HTTP JSON API 与静态看板服务，仅使用 Go 标准库。
package api

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"runtime/debug"
	"time"

	"campaignboard/internal/engine"
	"campaignboard/web"
)

// Server 持有应用服务与路由。
type Server struct {
	svc *engine.Service
	mux *http.ServeMux
}

// New 创建 API 服务器并注册路由。
func New(svc *engine.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.registerRoutes()
	return s
}

// Handler 返回带日志与恢复中间件的根 Handler。
func (s *Server) Handler() http.Handler {
	return s.recoverMiddleware(s.loggingMiddleware(s.mux))
}

func (s *Server) registerRoutes() {
	m := s.mux
	m.HandleFunc("GET /api/health", s.handleHealth)

	m.HandleFunc("GET /api/mock/channels", s.handleMockChannels)
	m.HandleFunc("GET /api/mock/goals", s.handleMockGoals)
	m.HandleFunc("GET /api/mock/suggestions", s.handleMockSuggestions)
	m.HandleFunc("GET /api/mock/fault", s.handleFaultGet)
	m.HandleFunc("POST /api/mock/fault", s.handleFaultSet)

	m.HandleFunc("GET /api/campaigns", s.handleCampaignList)
	m.HandleFunc("POST /api/campaigns", s.handleCampaignCreate)
	m.HandleFunc("GET /api/campaigns/{id}", s.handleCampaignGet)
	m.HandleFunc("POST /api/campaigns/{id}/delay", s.handleDelay)
	m.HandleFunc("POST /api/campaigns/{id}/channel-delay", s.handleChannelDelay)

	m.HandleFunc("POST /api/campaigns/{id}/tasks/{tid}/start", s.handleTaskStart)
	m.HandleFunc("POST /api/campaigns/{id}/tasks/{tid}/complete", s.handleTaskComplete)
	m.HandleFunc("POST /api/campaigns/{id}/tasks/{tid}/execute", s.handleTaskExecute)
	m.HandleFunc("POST /api/campaigns/{id}/tasks/{tid}/move", s.handleTaskMove)
	m.HandleFunc("POST /api/campaigns/{id}/tasks/{tid}/lock", s.handleTaskLock)
	m.HandleFunc("POST /api/campaigns/{id}/tasks/{tid}/unlock", s.handleTaskUnlock)

	m.HandleFunc("GET /api/compensations", s.handleCompList)
	m.HandleFunc("POST /api/compensations/{id}/actions/{action}", s.handleCompAction)
	m.HandleFunc("GET /api/locks", s.handleLockList)

	// 原生 HTML/JS 看板（嵌入资源）。
	m.Handle("GET /", http.FileServer(http.FS(web.Assets)))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

// decodeBody 解析 JSON 请求体；空体返回 nil（用于无参动作）。
func decodeBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(stringsTrimSpace(body)) == 0 {
		return nil
	}
	return json.Unmarshal(body, dst)
}

func stringsTrimSpace(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\n' || b[0] == '\r' || b[0] == '\t') {
		b = b[1:]
	}
	return b
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
	})
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v\n%s", rec, debug.Stack())
				writeError(w, http.StatusInternalServerError, "internal", "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
