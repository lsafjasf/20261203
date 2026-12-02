// Package httpapi 用标准库 net/http 暴露评测集管理接口与静态页面。
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"evalset/internal/service"
	"evalset/internal/store"
)

// Handler 持有应用服务并注册路由。
type Handler struct {
	svc *service.Service
	mux *http.ServeMux
}

// New 构造路由处理器。
func New(svc *service.Service) *Handler {
	handler := &Handler{svc: svc, mux: http.NewServeMux()}
	handler.routes()
	return handler
}

func (handler *Handler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	handler.mux.ServeHTTP(writer, request)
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

// mapStatus 把领域错误映射为 HTTP 状态码。
func mapStatus(writer http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(writer, http.StatusNotFound, err.Error())
		return
	}
	writeError(writer, http.StatusBadRequest, err.Error())
}
