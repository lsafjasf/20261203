package ledger

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strings"
)

// Handler 装配 HTTP 路由：/api/* 为 JSON 接口，其余路径服务原生 HTML/JS 清单页。
type Handler struct {
	svc       *Service
	webFS     fs.FS
	seedBytes []byte
}

// NewHandler 创建 HTTP 处理器。webFS 应为包含 index.html/app.js/styles.css 的文件系统。
func NewHandler(svc *Service, webFS fs.FS, seedBytes []byte) *Handler {
	return &Handler{svc: svc, webFS: webFS, seedBytes: seedBytes}
}

// Routes 构建并返回 http.Handler（Go 1.22+ 方法路由模式，Go 1.24 标准库）。
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", h.handleHealth)
	mux.HandleFunc("GET /api/overview", h.handleOverview)
	mux.HandleFunc("GET /api/apps", h.handleApps)
	mux.HandleFunc("GET /api/manifest", h.handleManifest)
	mux.HandleFunc("GET /api/dependencies", h.handleDependencies)
	mux.HandleFunc("GET /api/licenses/snapshots", h.handleSnapshots)
	mux.HandleFunc("GET /api/risks", h.handleRisks)
	mux.HandleFunc("GET /api/notes", h.handleListNotes)
	mux.HandleFunc("PUT /api/notes", h.handleSaveNote)
	mux.HandleFunc("POST /api/notes/batch", h.handleBatchNotes)
	mux.HandleFunc("POST /api/import", h.handleImport)
	mux.HandleFunc("POST /api/import/seed", h.handleImportSeed)
	mux.HandleFunc("POST /api/upgrade", h.handleUpgrade)
	mux.HandleFunc("GET /api/upgrades", h.handleEvents)
	mux.HandleFunc("GET /api/mock/anomalies", h.handleMockAnomalies)
	mux.HandleFunc("GET /api/mock/suggestions", h.handleMockSuggestions)
	mux.HandleFunc("GET /api/upgrade-options", h.handleUpgradeOptions)

	// 根兜底：/api/* 未命中返回 JSON 404；其余路径服务原生 HTML/JS 静态资源。
	var staticHandler http.Handler
	if h.webFS != nil {
		staticHandler = http.FileServer(http.FS(h.webFS))
	} else {
		staticHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, map[string]string{"service": "deplicense", "note": "web assets not embedded"})
		})
	}
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" {
			h.handleAPINotFound(w, r)
			return
		}
		staticHandler.ServeHTTP(w, r)
	}))

	return requestLogger(mux)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (rec *statusRecorder) WriteHeader(code int) {
	rec.status = code
	rec.ResponseWriter.WriteHeader(code)
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d", r.Method, r.URL.RequestURI(), rec.status)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case IsNotFound(err):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error(), "code": "not_found"})
	case IsInvalidInput(err):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "code": "invalid_input"})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return errors.New("请求体为空")
	}
	return json.Unmarshal(body, dst)
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "service": "deplicense", "runtime": "go1.24-stdlib", "time": nowUTC(),
	})
}

func (h *Handler) handleOverview(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.Overview())
}

func (h *Handler) handleApps(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"apps": h.svc.ListApps()})
}

func (h *Handler) handleManifest(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rows := h.svc.ListManifest(ManifestFilter{
		AppID:    q.Get("appId"),
		Relation: q.Get("relation"),
		Status:   q.Get("status"),
		Query:    q.Get("q"),
	})
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "total": len(rows)})
}

func (h *Handler) handleDependencies(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"dependencies": h.svc.ListDependencies()})
}

func (h *Handler) handleSnapshots(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": h.svc.ListSnapshots()})
}

func (h *Handler) handleRisks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"risks": h.svc.ListRisks()})
}

func (h *Handler) handleListNotes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"notes": h.svc.ListNotes()})
}

type noteRequest struct {
	AppID   string `json:"appId"`
	DepName string `json:"depName"`
	Text    string `json:"text"`
	Actor   string `json:"updatedBy"`
}

func (h *Handler) handleSaveNote(w http.ResponseWriter, r *http.Request) {
	var req noteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, ErrInvalidInput("JSON 解析失败: "+err.Error()))
		return
	}
	note, err := h.svc.SaveManualNote(req.AppID, req.DepName, req.Text, req.Actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"note": note})
}

type batchNotesRequest struct {
	Notes []NoteInput `json:"notes"`
}

func (h *Handler) handleBatchNotes(w http.ResponseWriter, r *http.Request) {
	var req batchNotesRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, ErrInvalidInput("JSON 解析失败: "+err.Error()))
		return
	}
	res, err := h.svc.BatchUpsertNotes(req.Notes)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// handleImport 接受原始清单 JSON；也兼容 {"manifest": {...}} 包装。
func (h *Handler) handleImport(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
	if err != nil {
		writeError(w, ErrInvalidInput("读取请求体失败: "+err.Error()))
		return
	}
	raw := body
	var wrapped struct {
		Manifest json.RawMessage `json:"manifest"`
	}
	if err := json.Unmarshal(body, &wrapped); err == nil && len(wrapped.Manifest) > 0 {
		var probe Manifest
		if err := json.Unmarshal(wrapped.Manifest, &probe); err == nil && len(probe.Apps) > 0 {
			raw = wrapped.Manifest
		}
	}
	res, err := h.svc.ImportManifest(raw, "upload")
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) handleImportSeed(w http.ResponseWriter, r *http.Request) {
	if len(h.seedBytes) == 0 {
		writeError(w, ErrNotFound("内置示例清单不可用"))
		return
	}
	res, err := h.svc.ImportManifest(h.seedBytes, "seed")
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type upgradeRequest struct {
	DepName       string `json:"depName"`
	TargetVersion string `json:"targetVersion"`
}

func (h *Handler) handleUpgrade(w http.ResponseWriter, r *http.Request) {
	var req upgradeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, ErrInvalidInput("JSON 解析失败: "+err.Error()))
		return
	}
	res, err := h.svc.UpgradeDep(req.DepName, req.TargetVersion)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) handleEvents(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"events": h.svc.ListEvents()})
}

func (h *Handler) handleMockAnomalies(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"anomalies": h.svc.AnomalyCatalog()})
}

func (h *Handler) handleMockSuggestions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	suggestions := h.svc.SuggestionsFor(q.Get("appId"), q.Get("depName"), q.Get("targetVersion"))
	writeJSON(w, http.StatusOK, map[string]any{"suggestions": suggestions})
}

func (h *Handler) handleUpgradeOptions(w http.ResponseWriter, r *http.Request) {
	depName := r.URL.Query().Get("depName")
	writeJSON(w, http.StatusOK, map[string]any{
		"depName": depName, "options": h.svc.Mock().UpgradeOptions(depName),
	})
}

func (h *Handler) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "接口不存在: " + r.Method + " " + r.URL.Path})
}
