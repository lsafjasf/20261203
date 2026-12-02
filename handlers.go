package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

type Server struct {
	store *Store
	mux   *http.ServeMux
}

func NewServer(store *Store) *Server {
	s := &Server{store: store, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/changes", s.handleCreateChange)
	s.mux.HandleFunc("POST /api/mappings", s.handleNewMapping)
	s.mux.HandleFunc("POST /api/mappings/rollback", s.handleRollback)
	s.mux.HandleFunc("POST /api/recalculate", s.handleRecalculate)
	s.mux.HandleFunc("POST /api/manual-checks", s.handleAddManualCheck)
	s.mux.HandleFunc("POST /api/manual-checks/toggle", s.handleToggleManualCheck)
	s.mux.HandleFunc("POST /api/na-marks", s.handleAddNAMark)
	s.mux.HandleFunc("POST /api/na-marks/remove", s.handleRemoveNAMark)
	s.mux.HandleFunc("POST /api/gaps/confirm", s.handleConfirmGap)
	s.mux.HandleFunc("POST /api/release", s.handleRelease)
	s.mux.HandleFunc("GET /api/mock/change-sources", s.handleMockChangeSources)
	s.mux.HandleFunc("GET /api/mock/config-suggestions", s.handleMockConfigSuggestions)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(r *http.Request, v any) error {
	if r.Body == nil {
		return errors.New("empty body")
	}
	return json.NewDecoder(r.Body).Decode(v)
}

// currentMapping loads the mapping store and returns the active version.
func (s *Server) currentMapping() (MappingStore, MappingVersion, error) {
	var ms MappingStore
	if err := s.store.view("mappings", &ms); err != nil {
		return ms, MappingVersion{}, err
	}
	for _, v := range ms.Versions {
		if v.Version == ms.Current {
			return ms, v, nil
		}
	}
	return ms, MappingVersion{}, errors.New("current mapping version not found")
}

// recomputeAll recomputes impacts and gaps for every change against the
// current mapping version. Confirmed exceptions are preserved; manual
// checks and N/A marks live in separate files keyed by stable item keys,
// so they survive recomputation automatically.
func (s *Server) recomputeAll() error {
	_, mv, err := s.currentMapping()
	if err != nil {
		return err
	}
	var changes []Change
	if err := s.store.view("changes", &changes); err != nil {
		return err
	}
	var impacts []ImpactItem
	var gaps []Gap
	if err := s.store.view("impacts", &impacts); err != nil {
		return err
	}
	if err := s.store.view("gaps", &gaps); err != nil {
		return err
	}
	for _, ch := range changes {
		items, gs := computeImpacts(ch, mv)
		impacts = mergeImpacts(impacts, items, ch.ID)
		gaps = mergeGaps(gaps, gs, ch.ID)
	}
	if err := s.store.put("impacts", impacts); err != nil {
		return err
	}
	return s.store.put("gaps", gaps)
}

// handleState returns the aggregated view for the impact list page.
func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	var ms MappingStore
	var changes []Change
	var impacts []ImpactItem
	var gaps []Gap
	var checks []ManualCheck
	var naMarks []NAMark
	var releases []ReleaseRecord
	for name, ptr := range map[string]any{
		"mappings": &ms, "changes": &changes, "impacts": &impacts,
		"gaps": &gaps, "manual_checks": &checks, "na_marks": &naMarks,
		"releases": &releases,
	} {
		if err := s.store.view(name, ptr); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mappings": ms, "changes": changes, "impacts": impacts,
		"gaps": gaps, "manualChecks": checks, "naMarks": naMarks,
		"releases": releases,
	})
}

// handleCreateChange registers a policy change and computes its impacts.
func (s *Server) handleCreateChange(w http.ResponseWriter, r *http.Request) {
	var ch Change
	if err := decode(r, &ch); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if ch.ID == "" || len(ch.Roles) == 0 {
		writeErr(w, http.StatusBadRequest, "id and roles are required")
		return
	}
	ch.CreatedAt = time.Now().UTC()
	var changes []Change
	err := s.store.mutate("changes", &changes, func() error {
		for _, c := range changes {
			if c.ID == ch.ID {
				return errors.New("change id already exists")
			}
		}
		changes = append(changes, ch)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	if err := s.recomputeAll(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ch)
}

// handleNewMapping appends a new mapping version and recomputes impacts.
func (s *Server) handleNewMapping(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Note    string         `json:"note"`
		Entries []MappingEntry `json:"entries"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.Entries) == 0 {
		writeErr(w, http.StatusBadRequest, "entries are required")
		return
	}
	var ms MappingStore
	err := s.store.mutate("mappings", &ms, func() error {
		v := MappingVersion{
			Version:   len(ms.Versions) + 1,
			CreatedAt: time.Now().UTC(),
			Note:      req.Note,
			Entries:   req.Entries,
		}
		ms.Versions = append(ms.Versions, v)
		ms.Current = v.Version
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.recomputeAll(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ms)
}

// handleRollback switches the active mapping back to an older version.
// Recomputing with the restored version recreates the old impacts.
func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version int `json:"version"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var ms MappingStore
	found := false
	err := s.store.mutate("mappings", &ms, func() error {
		for _, v := range ms.Versions {
			if v.Version == req.Version {
				found = true
			}
		}
		if !found {
			return errors.New("version not found")
		}
		ms.Current = req.Version
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if err := s.recomputeAll(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ms)
}

// handleRecalculate recomputes all impacts against the current mapping.
func (s *Server) handleRecalculate(w http.ResponseWriter, r *http.Request) {
	if err := s.recomputeAll(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "recalculated"})
}

// handleAddManualCheck appends a manual check item to manual_checks.json.
func (s *Server) handleAddManualCheck(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ItemKey string `json:"itemKey"`
		Text    string `json:"text"`
	}
	if err := decode(r, &req); err != nil || req.ItemKey == "" || req.Text == "" {
		writeErr(w, http.StatusBadRequest, "itemKey and text are required")
		return
	}
	var checks []ManualCheck
	var created ManualCheck
	err := s.store.mutate("manual_checks", &checks, func() error {
		created = ManualCheck{
			ID:        "mc-" + time.Now().UTC().Format("20060102150405.000000000"),
			ItemKey:   req.ItemKey,
			Text:      req.Text,
			CreatedAt: time.Now().UTC(),
		}
		checks = append(checks, created)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// handleToggleManualCheck flips the done flag of a manual check.
func (s *Server) handleToggleManualCheck(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID   string `json:"id"`
		Done bool   `json:"done"`
	}
	if err := decode(r, &req); err != nil || req.ID == "" {
		writeErr(w, http.StatusBadRequest, "id is required")
		return
	}
	var checks []ManualCheck
	found := false
	err := s.store.mutate("manual_checks", &checks, func() error {
		for i := range checks {
			if checks[i].ID == req.ID {
				checks[i].Done = req.Done
				found = true
			}
		}
		if !found {
			return errors.New("manual check not found")
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleAddNAMark marks an impact item as not applicable.
func (s *Server) handleAddNAMark(w http.ResponseWriter, r *http.Request) {
	var req NAMark
	if err := decode(r, &req); err != nil || req.ItemKey == "" {
		writeErr(w, http.StatusBadRequest, "itemKey is required")
		return
	}
	req.CreatedAt = time.Now().UTC()
	var marks []NAMark
	err := s.store.mutate("na_marks", &marks, func() error {
		for _, m := range marks {
			if m.ItemKey == req.ItemKey {
				return errors.New("already marked")
			}
		}
		marks = append(marks, req)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, req)
}

// handleRemoveNAMark removes a not-applicable mark.
func (s *Server) handleRemoveNAMark(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ItemKey string `json:"itemKey"`
	}
	if err := decode(r, &req); err != nil || req.ItemKey == "" {
		writeErr(w, http.StatusBadRequest, "itemKey is required")
		return
	}
	var marks []NAMark
	err := s.store.mutate("na_marks", &marks, func() error {
		out := marks[:0]
		for _, m := range marks {
			if m.ItemKey != req.ItemKey {
				out = append(out, m)
			}
		}
		marks = out
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleConfirmGap confirms a gap as an accepted exception. Confirmed
// exceptions survive later recalculations (see mergeGaps).
func (s *Server) handleConfirmGap(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID          string `json:"id"`
		ConfirmedBy string `json:"confirmedBy"`
	}
	if err := decode(r, &req); err != nil || req.ID == "" {
		writeErr(w, http.StatusBadRequest, "id is required")
		return
	}
	var gaps []Gap
	found := false
	err := s.store.mutate("gaps", &gaps, func() error {
		for i := range gaps {
			if gaps[i].ID == req.ID {
				now := time.Now().UTC()
				gaps[i].Status = "confirmed_exception"
				gaps[i].ConfirmedBy = req.ConfirmedBy
				gaps[i].ConfirmedAt = &now
				found = true
			}
		}
		if !found {
			return errors.New("gap not found")
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleRelease attempts to release a change. Any open gap blocks it.
func (s *Server) handleRelease(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ChangeID string `json:"changeId"`
	}
	if err := decode(r, &req); err != nil || req.ChangeID == "" {
		writeErr(w, http.StatusBadRequest, "changeId is required")
		return
	}
	var gaps []Gap
	if err := s.store.view("gaps", &gaps); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, mv, err := s.currentMapping()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	blockers := openBlockers(gaps, req.ChangeID)
	rec := ReleaseRecord{
		ChangeID: req.ChangeID,
		At:       time.Now().UTC(),
		OK:       len(blockers) == 0,
		Blockers: blockers,
		MappingV: mv.Version,
	}
	var releases []ReleaseRecord
	if err := s.store.mutate("releases", &releases, func() error {
		releases = append(releases, rec)
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !rec.OK {
		writeJSON(w, http.StatusConflict, rec)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleMockChangeSources(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, mockChangeSources())
}

func (s *Server) handleMockConfigSuggestions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, mockConfigSuggestions())
}
