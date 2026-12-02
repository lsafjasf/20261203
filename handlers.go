package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"time"
)

type Server struct {
	store *Store
}

func writeJSONResponse(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSONResponse(w, status, map[string]string{"error": msg})
}

type stateResponse struct {
	Entries  []*Entry               `json:"entries"`
	Draft    *Draft                 `json:"draft"`
	Sections map[string][]*NoteItem `json:"sections"`
	Versions []*Version             `json:"versions"`
}

func (s *Server) state(w http.ResponseWriter) {
	entries, err := s.store.LoadEntries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	draft, err := s.store.LoadDraft()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if draft == nil {
		draft = newDraft()
	}
	versions, err := s.store.ListVersions()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSONResponse(w, http.StatusOK, stateResponse{
		Entries:  entries,
		Draft:    draft,
		Sections: draft.sections(),
		Versions: versions,
	})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	s.state(w)
}

func (s *Server) handleGenerate(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	entries, err := s.store.LoadEntries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	draft, err := s.store.LoadDraft()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if draft == nil {
		draft = newDraft()
	}
	draft.regenerate(entries)
	if err := s.store.SaveDraft(draft); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.state(w)
}

func (s *Server) findEntry(entries []*Entry, id string) *Entry {
	for _, e := range entries {
		if e.ID == id {
			return e
		}
	}
	return nil
}

// transitionEntry applies a status change to one source entry and merges
// only that entry's draft section, leaving everything else untouched.
func (s *Server) transitionEntry(w http.ResponseWriter, r *http.Request, allowed map[EntryStatus]bool, next EntryStatus) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	id := r.PathValue("id")
	entries, err := s.store.LoadEntries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	entry := s.findEntry(entries, id)
	if entry == nil {
		writeError(w, http.StatusNotFound, "entry not found")
		return
	}
	if !allowed[entry.Status] {
		writeError(w, http.StatusConflict, "invalid status transition from "+string(entry.Status))
		return
	}
	entry.Status = next
	entry.UpdatedAt = time.Now().UTC()
	if err := s.store.SaveEntries(entries); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	draft, err := s.store.LoadDraft()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if draft == nil {
		draft = newDraft()
	}
	draft.mergeEntry(entry)
	if err := s.store.SaveDraft(draft); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.state(w)
}

func (s *Server) handleWithdraw(w http.ResponseWriter, r *http.Request) {
	s.transitionEntry(w, r, map[EntryStatus]bool{
		StatusUnreleased: true,
		StatusPublished:  true,
	}, StatusWithdrawn)
}

func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	s.transitionEntry(w, r, map[EntryStatus]bool{
		StatusPublished: true,
	}, StatusRolledBack)
}

func (s *Server) handleReopen(w http.ResponseWriter, r *http.Request) {
	s.transitionEntry(w, r, map[EntryStatus]bool{
		StatusWithdrawn:  true,
		StatusRolledBack: true,
	}, StatusUnreleased)
}

type noteUpdate struct {
	Text   *string `json:"text"`
	Hidden *bool   `json:"hidden"`
}

func (s *Server) handleUpdateNote(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	var upd noteUpdate
	if err := json.NewDecoder(r.Body).Decode(&upd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	draft, err := s.store.LoadDraft()
	if err != nil || draft == nil {
		writeError(w, http.StatusNotFound, "no draft")
		return
	}
	item, ok := draft.Items[r.PathValue("id")]
	if !ok {
		writeError(w, http.StatusNotFound, "note item not found")
		return
	}
	if upd.Text != nil {
		item.Text = *upd.Text
		item.Manual = item.Text != item.Generated
	}
	if upd.Hidden != nil {
		item.Hidden = *upd.Hidden
	}
	if err := s.store.SaveDraft(draft); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.state(w)
}

type orderUpdate struct {
	Kind string   `json:"kind"`
	IDs  []string `json:"ids"`
}

func (s *Server) handleOrder(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	var upd orderUpdate
	if err := json.NewDecoder(r.Body).Decode(&upd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	draft, err := s.store.LoadDraft()
	if err != nil || draft == nil {
		writeError(w, http.StatusNotFound, "no draft")
		return
	}
	current := map[string]bool{}
	for _, id := range draft.Order[upd.Kind] {
		current[id] = true
	}
	if len(upd.IDs) != len(current) {
		writeError(w, http.StatusBadRequest, "order must list every item of the section")
		return
	}
	for _, id := range upd.IDs {
		if !current[id] {
			writeError(w, http.StatusBadRequest, "unknown item in order: "+id)
			return
		}
	}
	draft.Order[upd.Kind] = upd.IDs
	if err := s.store.SaveDraft(draft); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.state(w)
}

func (s *Server) handlePublish(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	draft, err := s.store.LoadDraft()
	if err != nil || draft == nil {
		writeError(w, http.StatusNotFound, "no draft to publish")
		return
	}
	versions, err := s.store.ListVersions()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	id := nextVersionID(versions)
	version := draft.publish(id)
	total := 0
	for _, items := range version.Sections {
		total += len(items)
	}
	if total == 0 {
		writeError(w, http.StatusConflict, "nothing visible to publish")
		return
	}
	if err := s.store.SaveVersion(version); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	entries, err := s.store.LoadEntries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	changed := false
	for _, items := range version.Sections {
		for _, item := range items {
			if e := s.findEntry(entries, item.EntryID); e != nil && e.Status == StatusUnreleased {
				e.Status = StatusPublished
				e.UpdatedAt = time.Now().UTC()
				changed = true
			}
		}
	}
	if changed {
		if err := s.store.SaveEntries(entries); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	draft.Version = nextVersionID(append(versions, version))
	if err := s.store.SaveDraft(draft); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.state(w)
}

func (s *Server) handleGetVersion(w http.ResponseWriter, r *http.Request) {
	v, err := s.store.LoadVersion(r.PathValue("id"))
	if errors.Is(err, fs.ErrNotExist) {
		writeError(w, http.StatusNotFound, "version not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSONResponse(w, http.StatusOK, v)
}
