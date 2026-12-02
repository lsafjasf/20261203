package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed web
var webContent embed.FS

type server struct {
	app   *App
	files http.Handler
}

func newHandler(app *App) http.Handler {
	sub, _ := fs.Sub(webContent, "web")
	s := &server{app: app, files: http.FileServer(http.FS(sub))}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /api/bootstrap", s.bootstrap)
	mux.HandleFunc("POST /api/interpret", s.interpret)
	mux.HandleFunc("POST /api/preview", s.preview)
	mux.HandleFunc("POST /api/executions", s.execute)
	mux.HandleFunc("GET /api/executions/{id}", s.task)
	mux.HandleFunc("GET /api/filters", s.filters)
	mux.HandleFunc("GET /api/filters/{id}", s.filterDetail)
	mux.HandleFunc("POST /api/filters/{id}/execute", s.executeSaved)
	mux.HandleFunc("POST /api/demo/source-update", s.demoSourceUpdate)
	mux.HandleFunc("POST /api/demo/permission-revoke", s.demoPermissionRevoke)
	mux.HandleFunc("POST /api/demo/permission-restore", s.demoPermissionRestore)
	mux.Handle("/", s.files)
	return securityHeaders(mux)
}

func (s *server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) bootstrap(w http.ResponseWriter, _ *http.Request) {
	records, state := s.app.store.Data()
	fields := make([]FieldView, 0, len(fieldCatalog))
	for _, field := range fieldCatalog {
		fields = append(fields, FieldView{
			FieldDef: field, Permitted: permissionAllowed(state, field.Permission),
			SourceVersion: state.FieldVersions[field.Key],
		})
	}
	filters := s.app.store.ListFilters()
	cards := make([]FilterCard, 0, len(filters))
	for _, filter := range filters {
		card := FilterCard{
			ID: filter.ID, Title: filter.Title, Query: filter.Query, Status: filter.Status,
			MatchedCount: filter.Estimate.Matched, TotalCount: filter.Estimate.Total,
			Percent: filter.Estimate.Percent, RunCount: filter.RunCount,
			LatestExecutionID: filter.LatestExecutionID, UpdatedAt: filter.UpdatedAt,
		}
		if snapshot, ok := s.app.store.GetSnapshot(filter.SnapshotID); ok {
			card.RecalculatedCount = len(snapshot.RecalculatedNodeIDs)
			for _, leaf := range snapshot.LeafResults {
				if leaf.Status == leafDenied || leaf.Status == leafInvalid {
					card.InvalidConditionCount++
				}
			}
		}
		cards = append(cards, card)
	}
	writeJSON(w, http.StatusOK, BootstrapResponse{
		Viewer: effectiveViewer(state), Fields: fields, TotalRecords: len(records),
		SourceRevision: state.SourceRevision, State: state, Summary: demoSummary(state),
		Filters: cards, DemoControls: demoControls(state), MockProvider: "local-mock-v1",
	})
}

func (s *server) interpret(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Query string `json:"query"`
	}
	if !decodeBody(w, r, &input) {
		return
	}
	writeJSON(w, http.StatusOK, s.app.Interpret(strings.TrimSpace(input.Query)))
}

func (s *server) preview(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Tree *TreeNode `json:"tree"`
	}
	if !decodeBody(w, r, &input) {
		return
	}
	writeJSON(w, http.StatusOK, s.app.Preview(input.Tree))
}

func (s *server) execute(w http.ResponseWriter, r *http.Request) {
	var input ExecuteRequest
	if !decodeBody(w, r, &input) {
		return
	}
	result, err := s.app.Confirm(input)
	if err != nil {
		writeAppError(w, err)
		return
	}
	status := http.StatusCreated
	if result.Deduplicated {
		status = http.StatusOK
	}
	writeJSON(w, status, result)
}

func (s *server) executeSaved(w http.ResponseWriter, r *http.Request) {
	filterID := r.PathValue("id")
	result, err := s.app.Confirm(ExecuteRequest{FilterID: filterID})
	if err != nil {
		writeAppError(w, err)
		return
	}
	status := http.StatusCreated
	if result.Deduplicated {
		status = http.StatusOK
	}
	writeJSON(w, status, result)
}

func (s *server) task(w http.ResponseWriter, r *http.Request) {
	task, ok := s.app.store.GetTask(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "task_not_found", "任务不存在")
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (s *server) filters(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.app.store.ListFilters())
}

func (s *server) filterDetail(w http.ResponseWriter, r *http.Request) {
	filter, ok := s.app.store.GetFilter(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "filter_not_found", "筛选不存在")
		return
	}
	records, state := s.app.store.Data()
	snapshot, hasSnapshot := s.app.store.GetSnapshot(filter.SnapshotID)
	response := FilterDetailResponse{
		Filter: filter, Records: []map[string]any{},
		Columns: permittedFields(state), HiddenFields: []string{},
		RemainingFields: permittedFields(state),
	}
	if hasSnapshot {
		response.Snapshot = &snapshot
		idSet := map[string]bool{}
		for _, id := range snapshot.ResultIDs {
			idSet[id] = true
		}
		for _, record := range records {
			if idSet[record.ID] {
				response.Records = append(response.Records, visibleRecord(record, state))
			}
		}
	}
	for _, field := range fieldCatalog {
		if !permissionAllowed(state, field.Permission) {
			response.HiddenFields = append(response.HiddenFields, field.Label)
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *server) demoSourceUpdate(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Field string `json:"field"`
	}
	if !decodeBody(w, r, &input) {
		return
	}
	mutation, err := s.app.DemoSourceUpdate(input.Field)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, DemoMutationResponse{
		Report: mutation.Report, State: mutation.State, ChangedRows: mutation.ChangedRows,
		Message: sourceUpdateMessage(mutation),
	})
}

func (s *server) demoPermissionRevoke(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Permission string `json:"permission"`
	}
	if !decodeBody(w, r, &input) {
		return
	}
	mutation, err := s.app.DemoRevokePermission(input.Permission)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, DemoMutationResponse{
		Report: mutation.Report, State: mutation.State,
		Message: "权限已撤销，旧筛选中的相关条件已逐项标记失效",
	})
}

func (s *server) demoPermissionRestore(w http.ResponseWriter, r *http.Request) {
	mutation, err := s.app.DemoRestorePermissions()
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, DemoMutationResponse{
		Report: mutation.Report, State: mutation.State,
		Message: "权限已恢复，受影响条件已重新计算",
	})
}

func demoControls(state RuntimeState) []DemoControl {
	updates := []struct {
		Field       string
		Label       string
		Description string
	}{
		{"revenue", "更新年度收入", "将部分资料收入上调 9%，仅重算收入条件"},
		{"health", "更新健康度", "将部分资料健康度下调 9 分，仅重算健康度条件"},
		{"lastActiveDays", "推进活跃时间", "将部分资料活跃日期后移 21 天，仅重算活跃条件"},
		{"status", "变更客户状态", "轮换部分客户生命周期状态，仅重算状态条件"},
	}
	result := make([]DemoControl, 0, len(updates)+4)
	for _, update := range updates {
		result = append(result, DemoControl{
			ID: "source-" + update.Field, Kind: "source", Label: update.Label,
			Description: update.Description, Field: update.Field,
		})
	}
	permissions := []struct {
		Permission  string
		Label       string
		Description string
	}{
		{"finance.read", "撤销收入权限", "失效所有引用「年度收入」的条件"},
		{"success.read", "撤销健康度权限", "失效所有引用「账户健康度」的条件"},
		{"activity.read", "撤销活跃权限", "失效所有引用「最近活跃」的条件"},
		{"owner.read", "撤销负责人权限", "失效所有引用「负责人」的条件"},
	}
	for _, permission := range permissions {
		result = append(result, DemoControl{
			ID: "permission-" + permission.Permission, Kind: "permission",
			Label: permission.Label, Description: permission.Description,
			Permission: permission.Permission,
			Revoked:    slicesContains(state.RevokedPermissions, permission.Permission),
		})
	}
	return result
}

func visibleRecord(record Record, state RuntimeState) map[string]any {
	result := map[string]any{"id": record.ID, "name": record.Name}
	add := func(field, value string) {
		def, _ := fieldByKey(field)
		if permissionAllowed(state, def.Permission) {
			result[field] = value
		}
	}
	add("industry", record.Industry)
	add("region", record.Region)
	add("owner", record.Owner)
	add("status", record.Status)
	if permissionAllowed(state, "materials.read") {
		result["employees"] = record.Employees
	}
	if permissionAllowed(state, "finance.read") {
		result["revenue"] = record.Revenue
	}
	if permissionAllowed(state, "success.read") {
		result["health"] = record.Health
	}
	if permissionAllowed(state, "activity.read") {
		result["lastActiveDays"] = record.LastActiveDays
	}
	return result
}

func sourceUpdateMessage(mutation DemoMutation) string {
	field := fieldLabel(mutation.Report.Field)
	return field + "资料已更新；旧快照中的相关条件已标记并增量重算"
}

func slicesContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "请求内容不是有效 JSON")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeAppError(w http.ResponseWriter, err error) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		writeError(w, appErr.Status, appErr.Code, appErr.Message)
		return
	}
	writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, APIErrorEnvelope{Error: APIErrorBody{Code: code, Message: message}})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'")
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}
