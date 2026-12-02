package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

type server struct {
	store *Store
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return false
	}
	return true
}

func (srv *server) routes(w http.ResponseWriter, r *http.Request) {
	s := srv.store
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, http.StatusOK, s.Routes)
}

func (srv *server) createRoute(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Method        string   `json:"method"`
		Path          string   `json:"path"`
		SchemaVersion int      `json:"schemaVersion"`
		CallerIDs     []string `json:"callerIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Method = strings.ToUpper(strings.TrimSpace(in.Method))
	if in.Method == "" || !strings.HasPrefix(in.Path, "/") {
		writeErr(w, http.StatusBadRequest, "method 不能为空，path 必须以 / 开头")
		return
	}
	s := srv.store
	err := s.locked(func() error {
		if s.schemaByVersion(in.SchemaVersion) == nil {
			return fmt.Errorf("schema v%d 不存在", in.SchemaVersion)
		}
		for _, cid := range in.CallerIDs {
			found := false
			for _, c := range s.Callers {
				if c.ID == cid {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("调用方 %s 未登记", cid)
			}
		}
		rt := Route{
			ID:            fmt.Sprintf("route-%d", len(s.Routes)+1),
			Method:        in.Method,
			Path:          in.Path,
			SchemaVersion: in.SchemaVersion,
			CallerIDs:     in.CallerIDs,
			CreatedAt:     nowISO(),
		}
		s.Routes = append(s.Routes, rt)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.mu.Lock()
	rt := s.Routes[len(s.Routes)-1]
	s.mu.Unlock()
	writeJSON(w, http.StatusCreated, rt)
}

func (srv *server) routeDetail(w http.ResponseWriter, r *http.Request) {
	s := srv.store
	s.mu.Lock()
	defer s.mu.Unlock()
	rt := s.routeByID(r.PathValue("id"))
	if rt == nil {
		writeErr(w, http.StatusNotFound, "路由不存在")
		return
	}
	var examples []Example
	for _, ex := range s.Examples {
		if ex.RouteID == rt.ID {
			examples = append(examples, ex)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"route":    rt,
		"doc":      s.docByRoute(rt.ID),
		"examples": examples,
		"callers":  affectedCallers(s, rt),
	})
}

func (srv *server) createSchema(w http.ResponseWriter, r *http.Request) {
	var in SchemaVersion
	if !decode(w, r, &in) {
		return
	}
	s := srv.store
	err := s.locked(func() error {
		if in.Version <= 0 {
			max := 0
			for _, sc := range s.Schemas {
				if sc.Version > max {
					max = sc.Version
				}
			}
			in.Version = max + 1
		}
		if s.schemaByVersion(in.Version) != nil {
			return fmt.Errorf("schema v%d 已存在", in.Version)
		}
		in.ID = fmt.Sprintf("schema-v%d", in.Version)
		in.CreatedAt = timeNow()
		s.Schemas = append(s.Schemas, in)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, in)
}

func (srv *server) schemas(w http.ResponseWriter, r *http.Request) {
	s := srv.store
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, http.StatusOK, s.Schemas)
}
