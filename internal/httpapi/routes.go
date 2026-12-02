package httpapi

import (
	"net/http"
	"strconv"

	"readinglist/internal/service"
)

func (handler *Handler) routes() {
	mux := handler.mux
	mux.HandleFunc("GET /api/state", handler.getState)
	mux.HandleFunc("GET /api/projects", handler.listProjects)
	mux.HandleFunc("GET /api/resources", handler.listResources)
	mux.HandleFunc("POST /api/resources", handler.addResource)
	mux.HandleFunc("GET /api/recommendations", handler.listRecommendations)
	mux.HandleFunc("POST /api/recommendations/{id}/dismiss", handler.dismiss)
	mux.HandleFunc("POST /api/recommendations/{id}/pin", handler.setPin)
	mux.HandleFunc("POST /api/projects/{id}/revoke", handler.revokePermission)
	mux.HandleFunc("POST /api/projects/{id}/status", handler.updateProjectStatus)
	mux.HandleFunc("POST /api/projects/switch", handler.switchProject)
	mux.HandleFunc("GET /api/changes", handler.listChanges)
	mux.Handle("/", http.FileServer(http.FS(staticFiles())))
}

func (handler *Handler) getState(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, handler.svc.StateView())
}

func (handler *Handler) listProjects(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, handler.svc.StateView().Projects)
}

func (handler *Handler) listResources(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, handler.svc.StateView().Resources)
}

func (handler *Handler) addResource(writer http.ResponseWriter, request *http.Request) {
	var req service.AddResourceRequest
	if err := decodeJSON(request, &req); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	resource, err := handler.svc.AddResource(req)
	if err != nil {
		mapStatus(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, resource)
}

func (handler *Handler) listRecommendations(writer http.ResponseWriter, request *http.Request) {
	projectID := request.URL.Query().Get("projectId")
	activeOnly, _ := strconv.ParseBool(request.URL.Query().Get("activeOnly"))
	recommendations, err := handler.svc.Recommendations(projectID, activeOnly)
	if err != nil {
		mapStatus(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, recommendations)
}

func (handler *Handler) dismiss(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	rec, err := handler.svc.Dismiss(request.PathValue("id"), body.Reason)
	if err != nil {
		mapStatus(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, rec)
}

func (handler *Handler) setPin(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Pinned bool `json:"pinned"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	rec, err := handler.svc.SetPinned(request.PathValue("id"), body.Pinned)
	if err != nil {
		mapStatus(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, rec)
}

func (handler *Handler) revokePermission(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Role       string `json:"role"`
		Permission string `json:"permission"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	project, err := handler.svc.RevokePermission(request.PathValue("id"), body.Role, body.Permission)
	if err != nil {
		mapStatus(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, project)
}

func (handler *Handler) updateProjectStatus(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	project, err := handler.svc.UpdateProjectStatus(request.PathValue("id"), body.Status)
	if err != nil {
		mapStatus(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, project)
}

func (handler *Handler) switchProject(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		From string `json:"fromProjectId"`
		To   string `json:"toProjectId"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	change, err := handler.svc.SwitchProject(body.From, body.To)
	if err != nil {
		mapStatus(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, change)
}

func (handler *Handler) listChanges(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, handler.svc.Changes())
}
