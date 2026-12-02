package main

import (
	"net/http"
)

// mockHint 本地 mock 提供参数说明与建议。
func (srv *server) mockHint(w http.ResponseWriter, r *http.Request) {
	f := Field{
		Name:     r.URL.Query().Get("name"),
		Type:     r.URL.Query().Get("type"),
		Required: r.URL.Query().Get("required") == "true",
	}
	if f.Name == "" {
		writeErr(w, http.StatusBadRequest, "缺少 name 参数")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"description": mockDescribe(f),
		"suggestions": mockSuggest(f),
	})
}

// impact 汇总失效示例与受影响调用方。
func (srv *server) impact(w http.ResponseWriter, r *http.Request) {
	s := srv.store
	s.mu.Lock()
	defer s.mu.Unlock()
	type routeImpact struct {
		RouteID         string   `json:"routeId"`
		Method          string   `json:"method"`
		Path            string   `json:"path"`
		StaleExamples   []string `json:"staleExamples"`
		AffectedCallers []Caller `json:"affectedCallers"`
	}
	var out []routeImpact
	for _, rt := range s.Routes {
		var stale []string
		for _, ex := range s.Examples {
			if ex.RouteID == rt.ID && ex.Stale {
				stale = append(stale, ex.ID)
			}
		}
		if len(stale) == 0 {
			continue
		}
		out = append(out, routeImpact{
			RouteID:         rt.ID,
			Method:          rt.Method,
			Path:            rt.Path,
			StaleExamples:   stale,
			AffectedCallers: affectedCallers(s, &rt),
		})
	}
	writeJSON(w, http.StatusOK, out)
}
