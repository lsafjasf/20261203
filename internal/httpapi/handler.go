// Package httpapi 暴露分派服务的 JSON HTTP 接口，
// 仅使用 Go 标准库 net/http。
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"contractdispatch/internal/assign"
	"contractdispatch/internal/store"
)

type Handler struct {
	engine *assign.Engine
	store  *store.Store
	mux    *http.ServeMux
}

func New(engine *assign.Engine, st *store.Store) *Handler {
	h := &Handler{engine: engine, store: st, mux: http.NewServeMux()}
	h.routes()
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) routes() {
	m := h.mux
	m.HandleFunc("GET /api/contracts", h.listContracts)
	m.HandleFunc("POST /api/contracts/parse", h.parseContract)
	m.HandleFunc("POST /api/contracts/{id}/dispatch", h.dispatchContract)
	m.HandleFunc("GET /api/contracts/{id}/risks", h.contractRisks)
	m.HandleFunc("POST /api/contracts/{id}/reassign", h.reassign)
	m.HandleFunc("POST /api/contracts/{id}/confirm", h.confirm)
	m.HandleFunc("POST /api/contracts/{id}/opinions", h.submitOpinion)
	m.HandleFunc("GET /api/reviewers", h.listReviewers)
	m.HandleFunc("POST /api/reviewers/{id}/capacity", h.updateCapacity)
	m.HandleFunc("GET /api/snapshots", h.listSnapshots)
	m.HandleFunc("GET /api/reassignments", h.listReassignments)
	m.HandleFunc("GET /api/opinions", h.listOpinions)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func (h *Handler) listContracts(w http.ResponseWriter, r *http.Request) {
	contracts, err := h.store.LoadContracts()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	assignments, _ := h.store.LoadAssignments()
	opinions, _ := h.store.LoadOpinions()
	writeJSON(w, http.StatusOK, map[string]any{
		"contracts":   contracts,
		"assignments": assignments,
		"opinions":    opinions,
	})
}

type parseRequest struct {
	ContractID string `json:"contractId"`
	Name       string `json:"name"`
	Clauses    []struct {
		ID      string `json:"id"`
		Title   string `json:"title"`
		Text    string `json:"text"`
		Version string `json:"version"`
	} `json:"clauses"`
}

func (h *Handler) parseContract(w http.ResponseWriter, r *http.Request) {
	var req parseRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	in := assign.ParseInput{ContractID: req.ContractID, Name: req.Name}
	for _, c := range req.Clauses {
		in.Clauses = append(in.Clauses, assign.ParseClause{
			ID: c.ID, Title: c.Title, Text: c.Text, Version: c.Version,
		})
	}
	contract, err := h.engine.ParseContract(in)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, contract)
}

func (h *Handler) dispatchContract(w http.ResponseWriter, r *http.Request) {
	if err := h.engine.DispatchContract(r.PathValue("id")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "dispatched"})
}

func (h *Handler) contractRisks(w http.ResponseWriter, r *http.Request) {
	risks, err := h.store.LoadRisks()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	id := r.PathValue("id")
	filtered := make([]any, 0)
	for _, risk := range risks {
		if risk.ContractID == id {
			filtered = append(filtered, risk)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"risks": filtered})
}

type reassignRequest struct {
	ToUserID string `json:"toUserId"`
	Operator string `json:"operator"`
	Note     string `json:"note"`
	ClauseID string `json:"clauseId"`
}

func (h *Handler) reassign(w http.ResponseWriter, r *http.Request) {
	var req reassignRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	updated, err := h.engine.Reassign(assign.ReassignInput{
		ContractID: r.PathValue("id"),
		ClauseID:   req.ClauseID,
		ToUserID:   req.ToUserID,
		Operator:   req.Operator,
		Note:       req.Note,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

type clauseRequest struct {
	ClauseID string `json:"clauseId"`
}

func (h *Handler) confirm(w http.ResponseWriter, r *http.Request) {
	var req clauseRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	updated, err := h.engine.Confirm(r.PathValue("id"), req.ClauseID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

type opinionRequest struct {
	ClauseID   string `json:"clauseId"`
	ReviewerID string `json:"reviewerId"`
	Content    string `json:"content"`
}

func (h *Handler) submitOpinion(w http.ResponseWriter, r *http.Request) {
	var req opinionRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	opinion, err := h.engine.SubmitOpinion(assign.OpinionInput{
		ContractID: r.PathValue("id"),
		ClauseID:   req.ClauseID,
		ReviewerID: req.ReviewerID,
		Content:    req.Content,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, opinion)
}

func (h *Handler) listReviewers(w http.ResponseWriter, r *http.Request) {
	reviewers, err := h.store.LoadReviewers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reviewers": reviewers})
}

type capacityRequest struct {
	Capacity int `json:"capacity"`
}

func (h *Handler) updateCapacity(w http.ResponseWriter, r *http.Request) {
	var req capacityRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	reviewer, err := h.engine.UpdateCapacity(r.PathValue("id"), req.Capacity)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, reviewer)
}

func (h *Handler) listSnapshots(w http.ResponseWriter, r *http.Request) {
	snapshots, err := h.store.LoadSnapshots()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": snapshots})
}

func (h *Handler) listReassignments(w http.ResponseWriter, r *http.Request) {
	records, err := h.store.LoadReassignments()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reassignments": records})
}

func (h *Handler) listOpinions(w http.ResponseWriter, r *http.Request) {
	opinions, err := h.store.LoadOpinions()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"opinions": opinions})
}
