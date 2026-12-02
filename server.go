package main

import (
	"bytes"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
)

//go:embed web
var webFiles embed.FS

type ConfigError struct {
	Message string
}

func (e *ConfigError) Error() string {
	return e.Message
}

type Server struct {
	store *Store
	auth  *Auth

	maskerMu sync.RWMutex
	masker   *Masker
}

type apiError struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

type maskingState struct {
	Ready bool   `json:"ready"`
	Error string `json:"error,omitempty"`
}

type sessionResponse struct {
	Authenticated bool              `json:"authenticated"`
	User          *SessionInfo      `json:"user,omitempty"`
	AllowedFields []string          `json:"allowed_fields,omitempty"`
	AllFields     []FieldDefinition `json:"all_fields,omitempty"`
	Masking       maskingState      `json:"masking"`
	Access        *AccessConfig     `json:"access,omitempty"`
}

type overviewResponse struct {
	Stats       StoreStats       `json:"stats"`
	Redaction   map[string]any   `json:"redaction"`
	Masking     maskingState     `json:"masking"`
	FailedSpans []map[string]any `json:"failed_spans"`
	Allowed     []string         `json:"allowed_fields"`
	Access      *AccessConfig    `json:"access,omitempty"`
}

func NewServer(store *Store) *Server {
	masker, err := NewMaskerFromEnv()
	if err != nil {
		log.Printf("masking policy error: %v (trace writes are paused)", err)
	}
	server := &Server{
		store:  store,
		auth:   NewAuthFromEnv(),
		masker: masker,
	}
	if masker != nil && masker.Ready() {
		if err := SeedDemoData(store, masker); err != nil {
			log.Printf("seed demo data: %v", err)
		}
	}
	return server
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/healthz", s.handleHealth)
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)
	mux.HandleFunc("GET /api/session", s.handleSession)
	mux.HandleFunc("GET /api/overview", s.handleOverview)
	mux.HandleFunc("GET /api/traces", s.handleTraces)
	mux.HandleFunc("GET /api/traces/{id}", s.handleTraceDetail)
	mux.HandleFunc("POST /api/traces", s.handleIngest)
	mux.HandleFunc("GET /api/failed-spans", s.handleFailedSpans)
	mux.HandleFunc("POST /api/mock/anomaly", s.handleMockAnomaly)
	mux.HandleFunc("POST /api/mock/validate", s.handleMockValidate)
	mux.HandleFunc("GET /api/admin/access", s.handleGetAccess)
	mux.HandleFunc("PUT /api/admin/access", s.handlePutAccess)
	mux.HandleFunc("POST /api/admin/masker/reload", s.handleReloadMasker)

	sub, err := fs.Sub(webFiles, "web/assets")
	if err != nil {
		panic(err)
	}
	static := http.FileServer(http.FS(sub))
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", static))
	mux.HandleFunc("GET /", s.handleIndex)

	return s.securityHeaders(mux)
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data, err := webFiles.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "page unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"masking_ready": s.maskerReady(),
		"server_time":   nowUTC(),
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body, 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "登录请求格式不正确")
		return
	}
	sessionID, info, ok := s.auth.Login(body.Username, body.Password)
	if !ok {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "用户名或密码错误")
		return
	}
	s.auth.SetSessionCookie(w, sessionID, info)
	writeJSON(w, http.StatusOK, s.sessionPayload(info))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if sessionID := s.auth.SessionID(r); sessionID != "" {
		s.auth.Logout(sessionID)
	}
	clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	info, ok := s.auth.Session(r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated": false,
			"masking":       s.maskingState(info, false),
		})
		return
	}
	writeJSON(w, http.StatusOK, s.sessionPayload(info))
}

func (s *Server) sessionPayload(info SessionInfo) sessionResponse {
	fields := s.fieldsFor(info)
	response := sessionResponse{
		Authenticated: true,
		User:          &info,
		AllowedFields: fields,
		AllFields:     allAccessFields,
		Masking:       s.maskingState(info, true),
	}
	if info.Role == RoleAdmin {
		access := s.store.Access()
		response.Access = &access
	}
	return response
}

func (s *Server) fieldsFor(info SessionInfo) []string {
	if info.Role == RoleAdmin {
		fields := make([]string, 0, len(allAccessFields))
		for _, field := range allAccessFields {
			fields = append(fields, field.Path)
		}
		return fields
	}
	access := s.store.Access()
	return append([]string(nil), access.InvestigatorFields...)
}

func (s *Server) maskingState(info SessionInfo, authenticated bool) maskingState {
	masker := s.currentMasker()
	state := maskingState{Ready: masker != nil && masker.Ready()}
	if authenticated && info.Role == RoleAdmin && masker != nil {
		state.Error = masker.ConfigError()
	}
	return state
}

func (s *Server) currentMasker() *Masker {
	s.maskerMu.RLock()
	defer s.maskerMu.RUnlock()
	return s.masker
}

func (s *Server) maskerReady() bool {
	masker := s.currentMasker()
	return masker != nil && masker.Ready()
}

func (s *Server) requireSession(w http.ResponseWriter, r *http.Request) (SessionInfo, bool) {
	info, ok := s.auth.Session(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication_required", "请先登录")
		return SessionInfo{}, false
	}
	return info, true
}

func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) (SessionInfo, bool) {
	info, ok := s.requireSession(w, r)
	if !ok {
		return SessionInfo{}, false
	}
	if info.Role != RoleAdmin {
		writeError(w, http.StatusForbidden, "admin_required", "仅管理员可执行此操作")
		return SessionInfo{}, false
	}
	return info, true
}

func (s *Server) ingestAuthorized(r *http.Request) bool {
	if info, ok := s.auth.Session(r); ok && info.Role == RoleAdmin {
		return true
	}
	expected := os.Getenv("INGEST_TOKEN")
	if expected == "" {
		expected = "local-ingest-token"
	}
	provided := r.Header.Get("X-Ingest-Token")
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, apiError{Error: code, Message: message})
}

func decodeJSON(r *http.Request, target any, maxBytes int64) error {
	if r.Body == nil {
		return errors.New("request body is required")
	}
	defer func() {
		_ = r.Body.Close()
	}()
	data, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > maxBytes {
		return errors.New("request body is too large")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func sortedAllowed(fields []string) []string {
	out := append([]string(nil), fields...)
	sort.Strings(out)
	return out
}

func redactionSummary(correlations []HashCorrelation) map[string]any {
	byKind := map[string]int{"api_key": 0, "personal_data": 0, "tool_credential": 0}
	for _, item := range correlations {
		byKind[item.Kind]++
	}
	return map[string]any{
		"total":   len(correlations),
		"by_kind": byKind,
	}
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	info, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	allowed := allowedSet(s.fieldsFor(info))
	admin := info.Role == RoleAdmin
	failed := s.store.FailedSpans()
	visibleFailed := make([]map[string]any, 0, minInt(5, len(failed)))
	for i := 0; i < len(failed) && len(visibleFailed) < 5; i++ {
		visibleFailed = append(visibleFailed, filterFailedSpan(failed[i], allowed, admin))
	}
	response := overviewResponse{
		Stats:       s.store.Stats(),
		Redaction:   redactionSummary(s.store.Correlations()),
		Masking:     s.maskingState(info, true),
		FailedSpans: visibleFailed,
		Allowed:     sortedAllowed(s.fieldsFor(info)),
	}
	if admin {
		access := s.store.Access()
		response.Access = &access
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleTraces(w http.ResponseWriter, r *http.Request) {
	info, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	allowed := allowedSet(s.fieldsFor(info))
	admin := info.Role == RoleAdmin
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))

	traces := s.store.Traces()
	filtered := make([]map[string]any, 0, len(traces))
	for _, trace := range traces {
		if statusFilter != "" && statusFilter != "all" {
			if !(admin || allowed["trace.status"]) || trace.Status != statusFilter {
				continue
			}
		}
		if query != "" && !traceMatches(trace, query, allowed, admin) {
			continue
		}
		filtered = append(filtered, filterTrace(trace, allowed, admin))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"traces":         filtered,
		"stats":          s.store.Stats(),
		"redaction":      redactionSummary(s.store.Correlations()),
		"masking":        s.maskingState(info, true),
		"allowed_fields": sortedAllowed(s.fieldsFor(info)),
	})
}

func traceMatches(trace Trace, query string, allowed map[string]bool, admin bool) bool {
	can := func(field string) bool { return admin || allowed[field] }
	if can("trace.name") && strings.Contains(strings.ToLower(trace.Name), query) {
		return true
	}
	if can("trace.model") && strings.Contains(strings.ToLower(trace.Model), query) {
		return true
	}
	if can("trace.status") && strings.Contains(strings.ToLower(trace.Status), query) {
		return true
	}
	for _, span := range trace.Spans {
		if can("span.name") && strings.Contains(strings.ToLower(span.Name), query) {
			return true
		}
		if can("span.model") && strings.Contains(strings.ToLower(span.Model), query) {
			return true
		}
		if can("span.prompt") && strings.Contains(strings.ToLower(span.Prompt), query) {
			return true
		}
	}
	return false
}

func (s *Server) handleTraceDetail(w http.ResponseWriter, r *http.Request) {
	info, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	trace, found := s.store.GetTrace(r.PathValue("id"))
	if !found {
		writeError(w, http.StatusNotFound, "trace_not_found", "未找到该调用链")
		return
	}
	allowed := allowedSet(s.fieldsFor(info))
	admin := info.Role == RoleAdmin
	correlations := filterCorrelations(s.store.Correlations(), trace.ID, allowed, admin)
	writeJSON(w, http.StatusOK, map[string]any{
		"trace":             filterTrace(trace, allowed, admin),
		"correlations":      correlations,
		"allowed_fields":    sortedAllowed(s.fieldsFor(info)),
		"masking":           s.maskingState(info, true),
		"correlation_total": len(correlations),
	})
}

func filterCorrelations(items []HashCorrelation, traceID string, allowed map[string]bool, admin bool) []HashCorrelation {
	out := make([]HashCorrelation, 0)
	for _, item := range items {
		if item.TraceID != traceID {
			continue
		}
		if admin || correlationFieldAllowed(item.Field, allowed) {
			out = append(out, item)
		}
	}
	return out
}

func correlationFieldAllowed(field string, allowed map[string]bool) bool {
	switch {
	case strings.HasPrefix(field, "span.tool"):
		return allowed["span.tool"]
	case strings.HasPrefix(field, "span.attributes"):
		return allowed["span.attributes"]
	default:
		return allowed[field]
	}
}

func (s *Server) handleFailedSpans(w http.ResponseWriter, r *http.Request) {
	info, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	allowed := allowedSet(s.fieldsFor(info))
	admin := info.Role == RoleAdmin
	traceFilter := strings.TrimSpace(r.URL.Query().Get("trace_id"))
	items := s.store.FailedSpans()
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if traceFilter != "" && item.TraceID != traceFilter {
			continue
		}
		out = append(out, filterFailedSpan(item, allowed, admin))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"failed_spans":   out,
		"allowed_fields": sortedAllowed(s.fieldsFor(info)),
	})
}

func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	if !s.ingestAuthorized(r) {
		writeError(w, http.StatusUnauthorized, "ingest_unauthorized", "缺少有效的摄取凭证")
		return
	}
	if !s.maskerReady() {
		log.Printf("ingest rejected: masking configuration error")
		writeError(w, http.StatusUnprocessableEntity, "masking_configuration_error", "脱敏策略不可用，链路写入已暂停，请检查脱敏配置")
		return
	}

	data, err := io.ReadAll(io.LimitReader(r.Body, 2*1024*1024+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "无法读取请求体")
		return
	}
	if len(data) > 2*1024*1024 {
		writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "链路数据超过 2 MiB 限制")
		return
	}

	trace, err := decodeTracePayload(data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_trace", err.Error())
		return
	}
	trace, err = normalizeIncomingTrace(trace)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_trace", err.Error())
		return
	}
	if _, exists := s.store.GetTrace(trace.ID); exists {
		writeError(w, http.StatusConflict, "trace_exists", "Trace ID 已存在")
		return
	}

	masked := cloneTrace(trace)
	masker := s.currentMasker()
	correlations, err := masker.MaskTrace(&masked)
	if err != nil {
		log.Printf("ingest %q rejected: masking failed (%s); no span was written", trace.ID, maskingFailureCode(err))
		writeError(w, http.StatusUnprocessableEntity, "masking_configuration_error", "脱敏失败，链路日志未写入。请检查脱敏规则与字段配置")
		return
	}
	if err := s.store.AddTrace(masked, correlations); err != nil {
		if strings.Contains(err.Error(), "already exists") {
			writeError(w, http.StatusConflict, "trace_exists", "Trace ID 已存在")
			return
		}
		log.Printf("ingest %q persistence error: %v", trace.ID, err)
		writeError(w, http.StatusInternalServerError, "persistence_error", "链路持久化失败")
		return
	}
	log.Printf("trace accepted id=%s spans=%d correlations=%d", masked.ID, len(masked.Spans), len(correlations))

	failedCount := 0
	for _, span := range masked.Spans {
		if span.Status == "failed" {
			failedCount++
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":                     masked.ID,
		"status":                 masked.Status,
		"span_count":             len(masked.Spans),
		"correlation_count":      len(correlations),
		"failed_spans_persisted": failedCount,
	})
}

func maskingFailureCode(err error) string {
	if errors.Is(err, ErrMaskingUnavailable) {
		return "policy_unavailable"
	}
	return "mask_operation_failed"
}

func decodeTracePayload(data []byte) (Trace, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		return Trace{}, errors.New("链路数据必须是 JSON 对象")
	}
	var raw []byte
	if nested, ok := probe["trace"]; ok {
		raw = nested
	} else {
		raw = data
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var trace Trace
	if err := decoder.Decode(&trace); err != nil {
		return Trace{}, errors.New("链路 JSON 结构不正确：" + err.Error())
	}
	return trace, nil
}

func normalizeIncomingTrace(trace Trace) (Trace, error) {
	trace.ID = strings.TrimSpace(trace.ID)
	if trace.ID == "" {
		trace.ID = randomID("trc_", 10)
	}
	trace.Name = strings.TrimSpace(trace.Name)
	if trace.Name == "" {
		trace.Name = "未命名调用链"
	}
	trace.Status = strings.ToLower(strings.TrimSpace(trace.Status))
	if trace.Status == "" {
		trace.Status = "ok"
	}
	if trace.Status != "ok" && trace.Status != "failed" && trace.Status != "running" {
		return Trace{}, errors.New("status 必须为 ok、failed 或 running")
	}
	if trace.Environment == "" {
		trace.Environment = "production"
	}
	if trace.StartedAt.IsZero() {
		trace.StartedAt = nowUTC()
	}
	if trace.DurationMS < 0 {
		return Trace{}, errors.New("duration_ms 不能为负数")
	}
	if len(trace.Spans) == 0 {
		return Trace{}, errors.New("至少需要一个 Span")
	}
	if len(trace.Spans) > 200 {
		return Trace{}, errors.New("单个链路最多允许 200 个 Span")
	}

	failedCount := 0
	for i := range trace.Spans {
		span := &trace.Spans[i]
		span.ID = strings.TrimSpace(span.ID)
		if span.ID == "" {
			span.ID = randomID("spn_", 8)
		}
		span.TraceID = trace.ID
		if strings.TrimSpace(span.Name) == "" {
			span.Name = "未命名 Span"
		}
		if strings.TrimSpace(span.Kind) == "" {
			span.Kind = "llm"
		}
		span.Status = strings.ToLower(strings.TrimSpace(span.Status))
		if span.Status == "" {
			span.Status = "ok"
		}
		if span.Status != "ok" && span.Status != "failed" && span.Status != "running" {
			return Trace{}, fmt.Errorf("span %s 的 status 必须为 ok、failed 或 running", span.ID)
		}
		if span.StartedAt.IsZero() {
			span.StartedAt = trace.StartedAt
		}
		if span.DurationMS < 0 {
			return Trace{}, fmt.Errorf("span %s 的 duration_ms 不能为负数", span.ID)
		}
		if span.Status == "failed" {
			failedCount++
		}
	}
	if failedCount > 0 && trace.Status != "running" {
		trace.Status = "failed"
	}
	return trace, nil
}

func (s *Server) handleGetAccess(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	access := s.store.Access()
	writeJSON(w, http.StatusOK, map[string]any{
		"access":     access,
		"all_fields": allAccessFields,
		"masking":    s.maskingState(SessionInfo{Role: RoleAdmin}, true),
	})
}

func (s *Server) handlePutAccess(w http.ResponseWriter, r *http.Request) {
	info, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	var body struct {
		InvestigatorFields []string `json:"investigator_fields"`
	}
	if err := decodeJSON(r, &body, 128*1024); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "字段白名单格式不正确")
		return
	}
	fields, err := validateAccessFields(body.InvestigatorFields)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid_field_config", "字段白名单包含无效配置："+err.Error())
		return
	}
	if err := s.store.UpdateAccess(fields, info.Username); err != nil {
		log.Printf("update access config: %v", err)
		writeError(w, http.StatusInternalServerError, "persistence_error", "字段白名单持久化失败")
		return
	}
	log.Printf("access config updated by=%s fields=%d", info.Username, len(fields))
	access := s.store.Access()
	writeJSON(w, http.StatusOK, map[string]any{
		"access":     access,
		"all_fields": allAccessFields,
	})
}

func (s *Server) handleReloadMasker(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	masker, err := NewMaskerFromEnv()
	s.maskerMu.Lock()
	s.masker = masker
	s.maskerMu.Unlock()
	if err != nil {
		log.Printf("masking policy reload failed: %v", err)
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"masking": maskingState{Ready: false, Error: err.Error()},
		})
		return
	}
	if err := SeedDemoData(s.store, masker); err != nil {
		log.Printf("seed after masker reload: %v", err)
	}
	log.Printf("masking policy reloaded")
	writeJSON(w, http.StatusOK, map[string]any{
		"masking": maskingState{Ready: true},
	})
}
