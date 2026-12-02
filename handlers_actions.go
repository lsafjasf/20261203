package main

import (
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"
)

func (s *Server) handleListDrafts(w http.ResponseWriter, r *http.Request) {
	snap := s.store.Snapshot()
	status := r.URL.Query().Get("status")
	drafts := make([]*Draft, 0, len(snap.Drafts))
	for _, d := range snap.Drafts {
		if status != "" && d.Status != status {
			continue
		}
		drafts = append(drafts, d)
	}
	writeJSON(w, http.StatusOK, map[string]any{"drafts": drafts})
}

func (s *Server) handleCreateDraft(w http.ResponseWriter, r *http.Request) {
	var in CreateDraftInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	d, err := s.store.CreateDraft(in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (s *Server) handleGetDraft(w http.ResponseWriter, r *http.Request) {
	d, err := s.store.GetDraft(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

type actorBody struct {
	Actor string `json:"actor"`
}

func (s *Server) handleRebaseDraft(w http.ResponseWriter, r *http.Request) {
	var body actorBody
	_ = decodeJSON(w, r, &body)
	d, err := s.store.RebaseDraft(r.PathValue("id"), body.Actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleSubmitDraft(w http.ResponseWriter, r *http.Request) {
	var body actorBody
	_ = decodeJSON(w, r, &body)
	app, err := s.store.SubmitDraft(r.PathValue("id"), body.Actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, app)
}

func (s *Server) handleListApplications(w http.ResponseWriter, _ *http.Request) {
	snap := s.store.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{"applications": snap.Applications})
}

func (s *Server) handleDecideApplication(w http.ResponseWriter, r *http.Request) {
	var in DecisionInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	app, ex, err := s.store.DecideApplication(r.PathValue("id"), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"application": app, "exception": ex})
}

func (s *Server) handleListExceptions(w http.ResponseWriter, _ *http.Request) {
	snap := s.store.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{"exceptions": snap.Exceptions})
}

func (s *Server) handleListReviews(w http.ResponseWriter, _ *http.Request) {
	snap := s.store.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{"reviews": snap.Reviews})
}

func (s *Server) handleResolveReview(w http.ResponseWriter, r *http.Request) {
	var in DecisionInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	rv, ex, err := s.store.ResolveReview(r.PathValue("id"), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"review": rv, "exception": ex})
}

func (s *Server) handleListEvents(w http.ResponseWriter, _ *http.Request) {
	snap := s.store.Snapshot()
	events := make([]AuditEvent, len(snap.Events))
	copy(events, snap.Events)
	// 最新事件在前，便于审计面板展示。
	for i, j := 0, len(events)-1; i < j; i, j = i+1, j-1 {
		events[i], events[j] = events[j], events[i]
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

func (s *Server) handleControlEvent(w http.ResponseWriter, r *http.Request) {
	var in ControlEventInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	result, err := s.store.ApplyControlEvent(in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleReset(w http.ResponseWriter, _ *http.Request) {
	state, err := s.store.Reset()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "registry": state.Registry})
}

func (s *Server) handleExpireCheck(w http.ResponseWriter, _ *http.Request) {
	expired, err := s.store.ExpireCheck()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"expired": expired})
}

// statusRecorder 捕获响应状态码用于访问日志。
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), rec.status, time.Since(start).Round(time.Millisecond))
	})
}

// staticHandler 优先服务磁盘 static/（与仓库约定一致），缺失时回退到内嵌资源。
func staticHandler() http.Handler {
	if _, err := os.Stat("static/index.html"); err == nil {
		return http.FileServer(http.Dir("static"))
	}
	sub, err := fs.Sub(embeddedStaticFS, "static")
	if err != nil {
		log.Fatalf("embed static fs: %v", err)
	}
	return http.FileServer(http.FS(sub))
}
