package main

import (
	"fmt"
	"net/http"
	"time"
)

func timeNow() time.Time { return time.Now().UTC() }

var errNotFound = fmt.Errorf("not found")

type validationError struct{ Errs []FieldError }

func (e *validationError) Error() string { return "示例校验失败" }

// rebindSchema 切换路由绑定的 Schema 版本，并标出失效示例与受影响调用方。
func (srv *server) rebindSchema(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version int `json:"version"`
	}
	if !decode(w, r, &in) {
		return
	}
	s := srv.store
	var stale []string
	var callers []Caller
	err := s.locked(func() error {
		rt := s.routeByID(r.PathValue("id"))
		if rt == nil {
			return errNotFound
		}
		schema := s.schemaByVersion(in.Version)
		if schema == nil {
			return fmt.Errorf("schema v%d 不存在", in.Version)
		}
		takeSnapshot(s, rt.ID, fmt.Sprintf("切换 schema 至 v%d 前自动快照", in.Version))
		rt.SchemaVersion = in.Version
		stale = markStaleExamples(s, rt.ID, schema)
		callers = affectedCallers(s, rt)
		return nil
	})
	if err == errNotFound {
		writeErr(w, http.StatusNotFound, "路由不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"staleExampleIds": stale,
		"affectedCallers": callers,
	})
}

// createExample 逐字段校验通过后才登记示例。
func (srv *server) createExample(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind       string `json:"kind"`
		StatusCode int    `json:"statusCode"`
		Body       string `json:"body"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Kind != "request" && in.Kind != "response" {
		writeErr(w, http.StatusBadRequest, "kind 必须是 request 或 response")
		return
	}
	s := srv.store
	var ex Example
	err := s.locked(func() error {
		rt := s.routeByID(r.PathValue("id"))
		if rt == nil {
			return errNotFound
		}
		schema := s.schemaByVersion(rt.SchemaVersion)
		if schema == nil {
			return fmt.Errorf("路由绑定的 schema v%d 不存在", rt.SchemaVersion)
		}
		ex = Example{
			ID:         fmt.Sprintf("ex-%d", len(s.Examples)+1),
			RouteID:    rt.ID,
			Kind:       in.Kind,
			StatusCode: in.StatusCode,
			Body:       in.Body,
		}
		if errs := validateExample(&ex, schema); len(errs) > 0 {
			return &validationError{Errs: errs}
		}
		ex.Valid = true
		s.Examples = append(s.Examples, ex)
		return nil
	})
	if ve, ok := err.(*validationError); ok {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": ve.Errs})
		return
	}
	if err == errNotFound {
		writeErr(w, http.StatusNotFound, "路由不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ex)
}

// validateRoute 生成前逐字段校验该路由全部示例与响应结构。
func (srv *server) validateRoute(w http.ResponseWriter, r *http.Request) {
	s := srv.store
	s.mu.Lock()
	defer s.mu.Unlock()
	rt := s.routeByID(r.PathValue("id"))
	if rt == nil {
		writeErr(w, http.StatusNotFound, "路由不存在")
		return
	}
	schema := s.schemaByVersion(rt.SchemaVersion)
	report := map[string][]FieldError{}
	for _, ex := range s.Examples {
		if ex.RouteID != rt.ID || ex.Stale {
			continue
		}
		if errs := validateExample(&ex, schema); len(errs) > 0 {
			report[ex.ID] = errs
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"routeId":       rt.ID,
		"schemaVersion": rt.SchemaVersion,
		"valid":         len(report) == 0,
		"errors":        report,
	})
}
