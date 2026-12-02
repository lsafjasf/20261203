// Package httpapi exposes the service over HTTP using only the Go standard
// library mux patterns available since Go 1.22 (built for Go 1.24).
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"configservice/internal/service"
	"configservice/internal/store"
)

// Handler holds the HTTP dependencies.
type Handler struct {
	svc *service.Service
}

// New creates a Handler wired to the service.
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// Routes registers every endpoint and the static diff page on mux.
func (h *Handler) Routes(mux *http.ServeMux, staticDir string) {
	mux.HandleFunc("GET /api/items", h.listItems)
	mux.HandleFunc("GET /api/items/{key}", h.getItem)
	mux.HandleFunc("GET /api/items/{key}/versions", h.getVersions)
	mux.HandleFunc("PUT /api/items/{key}", h.updateItem)
	mux.HandleFunc("POST /api/impact/recompute", h.recompute)
	mux.HandleFunc("GET /api/impact/latest", h.latestImpact)
	mux.HandleFunc("GET /api/acceptances", h.listAcceptances)
	mux.HandleFunc("POST /api/acceptances", h.createAcceptance)
	mux.HandleFunc("POST /api/acceptances/{id}/revert", h.revertAcceptance)
	mux.HandleFunc("POST /api/rollbacks/prepare", h.prepareRollback)
	mux.HandleFunc("POST /api/rollbacks/apply", h.applyRollback)
	mux.HandleFunc("GET /api/rollbacks", h.listRollbacks)
	fileServer := http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir)))
	mux.Handle("GET /static/", fileServer)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/static/index.html", http.StatusFound)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, target any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(target)
}

func (h *Handler) listItems(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.Items()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) getItem(w http.ResponseWriter, r *http.Request) {
	item, err := h.svc.Item(r.PathValue("key"))
	if errors.Is(err, service.ErrItemNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) getVersions(w http.ResponseWriter, r *http.Request) {
	versions, err := h.svc.Versions(r.PathValue("key"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, versions)
}

type updatePayload struct {
	CurrentValue *string   `json:"currentValue"`
	DefaultValue *string   `json:"defaultValue"`
	DependsOn    *[]string `json:"dependsOn"`
	Reason       string    `json:"reason"`
}

func (h *Handler) updateItem(w http.ResponseWriter, r *http.Request) {
	var payload updatePayload
	if err := decode(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, err := h.svc.Update(service.UpdateRequest{
		Key:          r.PathValue("key"),
		CurrentValue: payload.CurrentValue,
		DefaultValue: payload.DefaultValue,
		DependsOn:    payload.DependsOn,
		Reason:       payload.Reason,
	})
	if errors.Is(err, service.ErrItemNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if errors.Is(err, service.ErrNoChange) {
		writeError(w, http.StatusConflict, err)
		return
	}
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

type recomputePayload struct {
	RootKeys []string `json:"rootKeys"`
	Trigger  string   `json:"trigger"`
}

func (h *Handler) recompute(w http.ResponseWriter, r *http.Request) {
	var payload recomputePayload
	if err := decode(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if payload.Trigger == "" {
		payload.Trigger = "manual-recompute"
	}
	report, err := h.svc.Recompute(payload.RootKeys, payload.Trigger)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) latestImpact(w http.ResponseWriter, r *http.Request) {
	report, err := h.svc.LatestReport()
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) listAcceptances(w http.ResponseWriter, r *http.Request) {
	acceptances, err := h.svc.Acceptances()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, acceptances)
}

type acceptancePayload struct {
	ItemKey    string `json:"itemKey"`
	AcceptedBy string `json:"acceptedBy"`
	Reason     string `json:"reason"`
}

func (h *Handler) createAcceptance(w http.ResponseWriter, r *http.Request) {
	var payload acceptancePayload
	if err := decode(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	acceptance, err := h.svc.Accept(service.AcceptRequest{
		ItemKey: payload.ItemKey, AcceptedBy: payload.AcceptedBy, Reason: payload.Reason,
	})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusCreated, acceptance)
}

func (h *Handler) revertAcceptance(w http.ResponseWriter, r *http.Request) {
	acceptance, err := h.svc.RevertAcceptance(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, acceptance)
}

type rollbackRequestPayload struct {
	ItemKey       string `json:"itemKey"`
	TargetVersion int    `json:"targetVersion"`
	Reason        string `json:"reason"`
}

func (h *Handler) prepareRollback(w http.ResponseWriter, r *http.Request) {
	var payload rollbackRequestPayload
	if err := decode(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	plan, err := h.svc.PrepareRollback(service.RollbackPlanRequest{
		ItemKey: payload.ItemKey, TargetVersion: payload.TargetVersion, Reason: payload.Reason,
	})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (h *Handler) applyRollback(w http.ResponseWriter, r *http.Request) {
	var plan service.RollbackPlan
	if err := decode(r, &plan); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, err := h.svc.ApplyRollback(&plan)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) listRollbacks(w http.ResponseWriter, r *http.Request) {
	rollbacks, err := h.svc.Rollbacks()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, rollbacks)
}
