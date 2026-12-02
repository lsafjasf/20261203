package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"briefing/internal/briefing"
	"briefing/internal/models"
	"briefing/internal/store"
)

type Handler struct {
	svc   *briefing.Service
	store *store.Store
}

func New(svc *briefing.Service, st *store.Store) *Handler {
	return &Handler{svc: svc, store: st}
}

// Register wires every route onto a ServeMux using only the standard library.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/catalog", h.getCatalog)
	mux.HandleFunc("POST /api/briefing/generate", h.generate)
	mux.HandleFunc("GET /api/briefing", h.getBriefing)
	mux.HandleFunc("PUT /api/briefing/sections/{id}", h.updateSection)
	mux.HandleFunc("PUT /api/briefing/order", h.reorder)
	mux.HandleFunc("POST /api/briefing/refresh", h.refresh)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return false
	}
	return true
}

func (h *Handler) getCatalog(w http.ResponseWriter, r *http.Request) {
	metrics, conclusions, risks, decisions := h.svc.Catalog()
	writeJSON(w, http.StatusOK, map[string]any{
		"metrics": metrics, "conclusions": conclusions,
		"risks": risks, "decisions": decisions,
	})
}

func (h *Handler) generate(w http.ResponseWriter, r *http.Request) {
	var req models.GenerateRequest
	if !decode(w, r, &req) {
		return
	}
	b, err := h.svc.Generate(req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (h *Handler) getBriefing(w http.ResponseWriter, r *http.Request) {
	b, err := h.store.Get()
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "briefing has not been generated yet")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.svc.MarkStale(b)
	writeJSON(w, http.StatusOK, b)
}

func (h *Handler) updateSection(w http.ResponseWriter, r *http.Request) {
	sectionID := r.PathValue("id")
	var req models.UpdateSectionRequest
	if !decode(w, r, &req) {
		return
	}
	b, err := h.store.Mutate(func(b *models.Briefing) error {
		for i := range b.Sections {
			if b.Sections[i].ID != sectionID {
				continue
			}
			if req.Title != nil {
				b.Sections[i].Title = *req.Title
			}
			if req.Content != nil {
				b.Sections[i].Content = *req.Content
			}
			if req.Locked != nil {
				b.Sections[i].Locked = *req.Locked
			}
			return nil
		}
		return store.ErrNotFound
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "section not found: "+sectionID)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (h *Handler) reorder(w http.ResponseWriter, r *http.Request) {
	var req models.ReorderRequest
	if !decode(w, r, &req) {
		return
	}
	b, err := h.store.Mutate(func(b *models.Briefing) error {
		byID := make(map[string]int, len(b.Sections))
		for i, sec := range b.Sections {
			byID[sec.ID] = i
		}
		seen := map[string]bool{}
		next := make([]models.Section, 0, len(b.Sections))
		for _, id := range req.OrderedIDs {
			idx, ok := byID[id]
			if !ok || seen[id] {
				return errors.New("invalid or duplicated section id: " + id)
			}
			seen[id] = true
			next = append(next, b.Sections[idx])
		}
		if len(next) != len(b.Sections) {
			return errors.New("orderedIds must cover every section exactly once")
		}
		for i := range next {
			next[i].Order = i
		}
		b.Sections = next
		return nil
	})
	if err != nil {
		status := http.StatusBadRequest
		if !strings.Contains(err.Error(), "section") && !strings.Contains(err.Error(), "orderedIds") {
			status = http.StatusInternalServerError
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
	}
	if !decode(w, r, &req) {
		return
	}
	b, report, err := h.svc.RefreshSource(req.Kind, req.ID)
	if errors.Is(err, briefing.ErrUnknownSource) {
		writeError(w, http.StatusNotFound, "unknown source: "+req.Kind+"/"+req.ID)
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusConflict, "generate a briefing before refreshing sources")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b, "report": report})
}
