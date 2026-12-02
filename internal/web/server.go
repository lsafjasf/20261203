// Package web 提供原生 HTML/JavaScript 审批页面与 JSON API。
package web

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"time"

	"prapproval/internal/service"
)

//go:embed static
var staticFS embed.FS

// Server 持有业务服务并构造 HTTP 路由。
type Server struct {
	svc *service.Service
}

// New 构造带访问日志的 HTTP Handler。
func New(svc *service.Service) http.Handler {
	s := &Server{svc: svc}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/bootstrap", s.handleBootstrap)

	mux.HandleFunc("POST /api/mock/price-risk", s.handlePriceRisk)
	mux.HandleFunc("POST /api/mock/path-candidates", s.handlePathCandidates)

	mux.HandleFunc("POST /api/requisitions", s.handleCreateRequisition)
	mux.HandleFunc("GET /api/requisitions", s.handleListRequisitions)
	mux.HandleFunc("GET /api/requisitions/{id}", s.handleGetRequisition)
	mux.HandleFunc("POST /api/requisitions/{id}/approve", s.handleApprove)
	mux.HandleFunc("POST /api/requisitions/{id}/withdraw", s.handleWithdraw)

	mux.HandleFunc("POST /api/admin/budget-versions", s.handlePublishBudgetVersion)
	mux.HandleFunc("PATCH /api/admin/budget-versions/{id}", s.handleAdjustBudgetVersion)
	mux.HandleFunc("PUT /api/admin/roles/{role}/approver", s.handleAssignApprover)
	mux.HandleFunc("GET /api/events", s.handleEvents)

	staticSub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /", http.FileServer(http.FS(staticSub)))

	return requestLog(mux)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s %s -> %d (%s)", r.RemoteAddr, r.Method, r.URL.RequestURI(), rec.status, time.Since(start).Round(time.Millisecond))
	})
}
