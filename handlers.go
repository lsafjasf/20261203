package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", h.health)
	mux.HandleFunc("GET /api/incidents", h.listIncidents)
	mux.HandleFunc("POST /api/incidents", h.createIncident)
	mux.HandleFunc("GET /api/incidents/{id}", h.getIncident)
	mux.HandleFunc("PATCH /api/incidents/{id}/severity", h.changeSeverity)
	mux.HandleFunc("PUT /api/incidents/{id}/severity", h.changeSeverity)
	mux.HandleFunc("PATCH /api/incidents/{id}/phase", h.changePhase)
	mux.HandleFunc("PUT /api/incidents/{id}/phase", h.changePhase)
	mux.HandleFunc("PATCH /api/incidents/{id}/tasks/{taskId}", h.updateTask)
	mux.HandleFunc("POST /api/incidents/{id}/tasks/{taskId}/complete", h.completeTask)
	mux.HandleFunc("POST /api/incidents/{id}/tasks/{taskId}/note", h.addTaskNote)
	mux.HandleFunc("POST /api/incidents/{id}/workflow/execute", h.executeWorkflow)
	mux.HandleFunc("POST /api/incidents/{id}/workflow/retry", h.retryWorkflow)
	mux.HandleFunc("POST /api/incidents/{id}/workflow", h.executeWorkflow)
	mux.HandleFunc("GET /api/incidents/{id}/suggestions", h.suggestions)
	mux.HandleFunc("GET /api/incidents/{id}/notification-templates", h.incidentNotificationTemplates)
	mux.HandleFunc("GET /api/notification-templates", h.notificationTemplates)
	mux.HandleFunc("GET /api/mock/actions", h.mockActions)
	mux.Handle("GET /", h.webHandler())
	return securityHeaders(mux)
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "incident-response"})
}

func (h *Handler) listIncidents(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.service.ListIncidents())
}

func (h *Handler) createIncident(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Title    string   `json:"title"`
		Severity Severity `json:"severity"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, newAPIError(400, "invalid_json", err.Error()))
		return
	}
	if input.Severity == "" {
		input.Severity = SeveritySEV3
	}
	incident, err := h.service.CreateIncident(input.Title, input.Severity)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, incident)
}

func (h *Handler) getIncident(w http.ResponseWriter, r *http.Request) {
	incident, err := h.service.GetIncident(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, incident)
}

func (h *Handler) changeSeverity(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Severity Severity `json:"severity"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, newAPIError(400, "invalid_json", err.Error()))
		return
	}
	result, err := h.service.ChangeSeverity(r.PathValue("id"), input.Severity)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) changePhase(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Phase Phase `json:"phase"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, newAPIError(400, "invalid_json", err.Error()))
		return
	}
	incident, err := h.service.ChangePhase(r.PathValue("id"), input.Phase)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, incident)
}

func (h *Handler) updateTask(w http.ResponseWriter, r *http.Request) {
	var patch TaskPatch
	if err := decodeJSON(r, &patch); err != nil {
		writeError(w, newAPIError(400, "invalid_json", err.Error()))
		return
	}
	incident, err := h.service.UpdateTask(r.PathValue("id"), r.PathValue("taskId"), patch)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, incident)
}

func (h *Handler) completeTask(w http.ResponseWriter, r *http.Request) {
	var request CompleteTaskRequest
	if err := decodeJSONAllowEmpty(r, &request); err != nil {
		writeError(w, newAPIError(400, "invalid_json", err.Error()))
		return
	}
	incident, err := h.service.CompleteTask(r.PathValue("id"), r.PathValue("taskId"), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, incident)
}

func (h *Handler) addTaskNote(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ManualNote string `json:"manualNote"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, newAPIError(400, "invalid_json", err.Error()))
		return
	}
	note := request.ManualNote
	incident, err := h.service.UpdateTask(r.PathValue("id"), r.PathValue("taskId"), TaskPatch{ManualNote: &note})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, incident)
}

func (h *Handler) executeWorkflow(w http.ResponseWriter, r *http.Request) {
	var request WorkflowRequest
	if err := decodeJSONAllowEmpty(r, &request); err != nil {
		writeError(w, newAPIError(400, "invalid_json", err.Error()))
		return
	}
	result, err := h.service.ExecuteWorkflow(r.PathValue("id"), request, false)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) retryWorkflow(w http.ResponseWriter, r *http.Request) {
	var request WorkflowRequest
	if err := decodeJSONAllowEmpty(r, &request); err != nil {
		writeError(w, newAPIError(400, "invalid_json", err.Error()))
		return
	}
	result, err := h.service.ExecuteWorkflow(r.PathValue("id"), request, true)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) suggestions(w http.ResponseWriter, r *http.Request) {
	incident, err := h.service.GetIncident(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, suggestionsFor(incident.Severity, incident.Phase))
}

func (h *Handler) notificationTemplates(w http.ResponseWriter, r *http.Request) {
	severity := Severity(strings.TrimSpace(r.URL.Query().Get("severity")))
	if severity != "" && !validSeverity(severity) {
		writeError(w, newAPIError(400, "invalid_severity", "等级必须是 SEV1、SEV2 或 SEV3"))
		return
	}
	writeJSON(w, http.StatusOK, notificationTemplatesFor(severity))
}

func (h *Handler) incidentNotificationTemplates(w http.ResponseWriter, r *http.Request) {
	incident, err := h.service.GetIncident(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, notificationTemplatesFor(incident.Severity))
}

func (h *Handler) mockActions(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.service.ExternalActions())
}

func (h *Handler) webHandler() http.Handler {
	fileServer := http.FileServerFS(webContent)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, newAPIError(404, "not_found", "接口不存在"))
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}

func decodeJSON(r *http.Request, target any) error {
	if r.Body == nil {
		return errors.New("请求体不能为空")
	}
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("请求体不是有效 JSON: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("请求体只能包含一个 JSON 对象")
	}
	return nil
}

func decodeJSONAllowEmpty(r *http.Request, target any) error {
	if r.Body == nil {
		return nil
	}
	data, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("请求体不是有效 JSON: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		writeJSON(w, apiErr.Status, map[string]any{
			"error": map[string]string{"code": apiErr.Code, "message": apiErr.Message},
		})
		return
	}
	log.Printf("request failed: %v", err)
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"error": map[string]string{"code": "internal_error", "message": "服务内部错误"},
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
