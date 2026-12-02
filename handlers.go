package main

import (
	"encoding/json"
	"errors"
	"net/http"
)

type api struct {
	svc *Service
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, ErrNotFound) {
		status = http.StatusNotFound
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (a *api) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/reviews", a.listReviews)
	mux.HandleFunc("POST /api/reviews", a.createReview)
	mux.HandleFunc("POST /api/reviews/{id}/reevaluate", a.reevaluate)
	mux.HandleFunc("POST /api/risks/{id}/confirmations", a.confirm)
	mux.HandleFunc("POST /api/schema-changes", a.schemaChange)
	mux.HandleFunc("GET /api/risks/archived", a.archivedRisks)
	mux.HandleFunc("GET /api/snapshots", a.snapshots)
	mux.HandleFunc("GET /api/schema", a.schema)
	mux.Handle("GET /", http.FileServer(http.Dir("static")))
	return mux
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的 JSON 请求体: " + err.Error()})
		return false
	}
	return true
}

func (a *api) listReviews(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.svc.ListReviews())
}

func (a *api) createReview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SQL string `json:"sql"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.SQL == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sql 不能为空"})
		return
	}
	review, err := a.svc.CreateReview(req.SQL)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, review)
}

func (a *api) reevaluate(w http.ResponseWriter, r *http.Request) {
	diff, err := a.svc.Reevaluate(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, diff)
}

func (a *api) confirm(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Operator    string `json:"operator"`
		Decision    string `json:"decision"`
		Note        string `json:"note"`
		BaseVersion int    `json:"baseVersion"`
	}
	if !decode(w, r, &req) {
		return
	}
	conf, err := a.svc.Confirm(r.PathValue("id"), req.Operator, req.Decision, req.Note, req.BaseVersion)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, conf)
}

func (a *api) schemaChange(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Table string `json:"table"`
		Kind  string `json:"kind"` // schema | index
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Table == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "table 不能为空"})
		return
	}
	diffs, err := a.svc.ApplySchemaChange(req.Table, req.Kind)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reopened": len(diffs), "planDiffs": diffs})
}

func (a *api) archivedRisks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.svc.ArchivedRisks())
}

func (a *api) snapshots(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.svc.Snapshots())
}

func (a *api) schema(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.svc.Schema())
}
