package router

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type api struct {
	store  *Store
	engine *Engine
}

func NewAPI(store *Store) http.Handler {
	service := &api{store: store, engine: NewEngine(store)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/bootstrap", service.handleBootstrap)
	mux.HandleFunc("GET /api/decisions", service.handleDecisions)
	mux.HandleFunc("GET /api/decisions/{id}", service.handleDecision)
	mux.HandleFunc("GET /api/compare", service.handleCompare)
	mux.HandleFunc("GET /api/policies", service.handlePolicies)
	mux.HandleFunc("POST /api/policy", service.handleActivePolicy)
	mux.HandleFunc("POST /api/route", service.handleRoute)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "time": time.Now().UTC()})
	})
	return mux
}

func NewServer(store *Store, webDir string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/api/", NewAPI(store))
	if webDir == "" {
		webDir = "web"
	}
	if _, err := os.Stat(webDir); err != nil {
		slog.Warn("web directory is unavailable", "path", webDir, "error", err)
	}
	mux.Handle("/", http.FileServer(http.Dir(webDir)))
	return withAccessLog(withSecurityHeaders(mux))
}

func (a *api) handleBootstrap(w http.ResponseWriter, _ *http.Request) {
	decisions := a.store.Decisions()
	fallbacksUsed := 0
	for _, decision := range decisions {
		if decision.FallbackUsed {
			fallbacksUsed++
		}
	}
	latest := decisions
	if len(latest) > 8 {
		latest = latest[:8]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"active_version": a.store.ActivePolicy().ID,
		"policies":       a.store.Policies(),
		"tasks":          Tasks,
		"models":         Models,
		"decisions":      latest,
		"stats": map[string]any{
			"decisions_total": len(decisions),
			"fallbacks_used":  fallbacksUsed,
			"models":          len(Models),
		},
	})
}

func (a *api) handleRoute(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request RouteRequest
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "请求 JSON 无法解析："+err.Error())
		return
	}
	decision, err := a.engine.Route(request)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"decision": decision,
		"weights":  decision.Weights,
	})
}

func (a *api) handleDecisions(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 200 {
			writeError(w, http.StatusBadRequest, "limit 必须在 1 到 200 之间")
			return
		}
		limit = parsed
	}
	filter := DecisionFilter{
		Query:   r.URL.Query().Get("q"),
		Version: r.URL.Query().Get("version"),
		Task:    r.URL.Query().Get("task"),
		Limit:   limit,
	}
	decisions := a.store.SearchDecisions(filter)
	writeJSON(w, http.StatusOK, map[string]any{
		"decisions": decisions,
		"count":     len(decisions),
		"filter":    filter,
	})
}

func (a *api) handleDecision(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	decision, ok := a.store.Decision(id)
	if !ok {
		writeError(w, http.StatusNotFound, "未找到该决策记录")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"decision": decision})
}

func (a *api) handleCompare(w http.ResponseWriter, r *http.Request) {
	leftID := r.URL.Query().Get("left")
	rightID := r.URL.Query().Get("right")
	var left, right Decision
	var ok bool
	if leftID != "" {
		left, ok = a.store.Decision(leftID)
		if !ok {
			writeError(w, http.StatusNotFound, "左侧决策记录不存在")
			return
		}
	}
	if rightID != "" {
		right, ok = a.store.Decision(rightID)
		if !ok {
			writeError(w, http.StatusNotFound, "右侧决策记录不存在")
			return
		}
	}
	if leftID == "" || rightID == "" {
		decisions := a.store.Decisions()
		if len(decisions) < 2 {
			writeError(w, http.StatusUnprocessableEntity, "至少需要两条历史决策才能对比")
			return
		}
		if leftID == "" {
			left = decisions[1]
		}
		if rightID == "" {
			right = decisions[0]
		}
	}
	comparison := CompareDecisions(left, right)
	writeJSON(w, http.StatusOK, map[string]any{
		"comparison": comparison,
		"left_id":    left.ID,
		"right_id":   right.ID,
	})
}

func (a *api) handlePolicies(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.store.Policies())
}

func (a *api) handleActivePolicy(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var body struct {
		Version string `json:"version"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "请求 JSON 无法解析："+err.Error())
		return
	}
	body.Version = strings.TrimSpace(body.Version)
	if body.Version == "" {
		writeError(w, http.StatusBadRequest, "version 不能为空")
		return
	}
	policies, err := a.store.SetActivePolicy(body.Version)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"policies":       policies,
		"active_version": policies.ActiveVersion,
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Error("write response", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{
		"error":   http.StatusText(status),
		"message": message,
	})
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data:; connect-src 'self'; font-src 'self'")
		next.ServeHTTP(w, r)
	})
}

func withAccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			return
		}
		slog.Info("http request", "method", r.Method, "path", r.URL.Path, "duration", time.Since(start).Round(time.Microsecond))
	})
}

func ParsePort(value string) (int, error) {
	if value == "" {
		return 8080, nil
	}
	port, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("invalid PORT: %w", err)
	}
	if port < 1 || port > 65535 {
		return 0, errors.New("PORT must be between 1 and 65535")
	}
	return port, nil
}
