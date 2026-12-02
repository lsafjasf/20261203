package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"runtime"
)

// Server 组装 Store 与 HTTP 路由，全部基于 Go 1.24 标准库。
type Server struct {
	store *Store
	mux   *http.ServeMux
}

func NewServer(dataDir string) (*Server, error) {
	store, err := NewStore(dataDir)
	if err != nil {
		return nil, err
	}
	s := &Server{store: store, mux: http.NewServeMux()}
	s.routes()
	return s, nil
}

func (s *Server) Handler() http.Handler { return logRequests(s.mux) }

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("GET /api/health", s.handleHealth)
	m.HandleFunc("GET /api/bootstrap", s.handleBootstrap)
	m.HandleFunc("GET /api/policies", s.handlePolicies)
	m.HandleFunc("GET /api/review-conditions", s.handleReviewConditions)
	m.HandleFunc("GET /api/topics", s.handleTopics)
	m.HandleFunc("GET /api/mock/alternatives", s.handleMockAlternatives)

	m.HandleFunc("GET /api/drafts", s.handleListDrafts)
	m.HandleFunc("POST /api/drafts", s.handleCreateDraft)
	m.HandleFunc("GET /api/drafts/{id}", s.handleGetDraft)
	m.HandleFunc("POST /api/drafts/{id}/rebase", s.handleRebaseDraft)
	m.HandleFunc("POST /api/drafts/{id}/submit", s.handleSubmitDraft)

	m.HandleFunc("GET /api/applications", s.handleListApplications)
	m.HandleFunc("POST /api/applications/{id}/decide", s.handleDecideApplication)

	m.HandleFunc("GET /api/exceptions", s.handleListExceptions)
	m.HandleFunc("GET /api/reviews", s.handleListReviews)
	m.HandleFunc("POST /api/reviews/{id}/resolve", s.handleResolveReview)

	m.HandleFunc("GET /api/events", s.handleListEvents)
	m.HandleFunc("POST /api/control/events", s.handleControlEvent)
	m.HandleFunc("POST /api/control/reset", s.handleReset)
	m.HandleFunc("POST /api/control/expire-check", s.handleExpireCheck)

	m.Handle("GET /", staticHandler())
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return badRequest("请求体不是有效的 JSON：%v", err)
	}
	return nil
}

func writeError(w http.ResponseWriter, err error) {
	var he *HTTPError
	if errors.As(err, &he) {
		writeJSON(w, he.Status, map[string]any{"error": he.Msg})
		return
	}
	log.Printf("unexpected error: %v", err)
	writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "服务器内部错误"})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "exceptionflow",
		"go":      runtime.Version(),
		"time":    nowRFC(),
	})
}

// Bootstrap 一次性返回前端渲染所需的全部 JSON 配置与当前注册表。
func (s *Server) handleBootstrap(w http.ResponseWriter, _ *http.Request) {
	snap := s.store.Snapshot()
	cfg := s.store.Config()
	writeJSON(w, http.StatusOK, map[string]any{
		"service":             "exceptionflow",
		"registry":            snap.Registry,
		"policies":            cfg.Policies.Policies,
		"approvalAuthorities": cfg.Policies.ApprovalAuthorities,
		"reviewConditions":    cfg.Conditions.Conditions,
		"topics":              cfg.Mock.Topics,
	})
}

type policyView struct {
	PolicyVersion
	EffectiveStatus string             `json:"effectiveStatus"`
	Authority       *ApprovalAuthority `json:"authority,omitempty"`
}

func (s *Server) handlePolicies(w http.ResponseWriter, _ *http.Request) {
	snap := s.store.Snapshot()
	cfg := s.store.Config()
	views := make([]policyView, 0, len(cfg.Policies.Policies))
	for i := range cfg.Policies.Policies {
		pv := cfg.Policies.Policies[i]
		status := pv.Status
		if override, ok := snap.PolicyStatus[policyKey(pv.ID, pv.Version)]; ok && override != "" {
			status = override
		}
		var auth *ApprovalAuthority
		for j := range cfg.Policies.ApprovalAuthorities {
			a := cfg.Policies.ApprovalAuthorities[j]
			if a.ID == pv.ApprovalAuthorityID {
				auth = &a
				break
			}
		}
		views = append(views, policyView{PolicyVersion: pv, EffectiveStatus: status, Authority: auth})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"registry": snap.Registry,
		"policies": views,
	})
}

func (s *Server) handleReviewConditions(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"conditions": s.store.Config().Conditions.Conditions})
}

func (s *Server) handleTopics(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"topics": s.store.Config().Mock.Topics})
}

func (s *Server) handleMockAlternatives(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	snap := s.store.Snapshot()
	policyID := firstNonEmpty(q.Get("policyId"), snap.Registry.PolicyID)
	version := firstNonEmpty(q.Get("version"), snap.Registry.PolicyVersion)
	topic := q.Get("topic")
	alts, note, source := s.store.MockAlternatives(policyID, version, topic)
	writeJSON(w, http.StatusOK, map[string]any{
		"policyId": policyID, "policyVersion": version, "topic": topic,
		"impactNote": note, "source": source, "alternatives": alts,
	})
}
