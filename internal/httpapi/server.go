// Package httpapi 用 net/http 暴露资料推荐接口，
// 并通过 embed 提供原生 HTML/JavaScript 阅读清单页（无前端框架）。
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"readinglist/internal/service"
	"readinglist/internal/store"
)

type Handler struct {
	svc *service.Service
	mux *http.ServeMux
}

func New(svc *service.Service) http.Handler {
	handler := &Handler{svc: svc, mux: http.NewServeMux()}
	handler.routes()
	return handler.mux
}

func writeJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}

func writeError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, map[string]string{"error": message})
}

func decodeJSON(request *http.Request, target any) error {
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func mapStatus(writer http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(writer, http.StatusNotFound, err.Error())
		return
	}
	writeError(writer, http.StatusBadRequest, err.Error())
}
