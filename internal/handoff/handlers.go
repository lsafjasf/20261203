package handoff

import (
	"encoding/json"
	"net/http"
)

func (s *Server) saveCheckpoint(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		PlanHash string `json:"planHash"`
		Owner    string `json:"owner"`
		Note     string `json:"note"`
	}
	if !decode(w, r, &req) {
		return
	}
	cp, err := s.store.SaveCheckpoint(r.PathValue("id"), req.Token, req.PlanHash, req.Owner, req.Note)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, cp)
}

func (s *Server) savePermissions(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string   `json:"token"`
		Agent string   `json:"agent"`
		Allow []string `json:"allow"`
		Deny  []string `json:"deny"`
	}
	if !decode(w, r, &req) {
		return
	}
	snap, err := s.store.SavePermissions(r.PathValue("id"), req.Token, req.Agent, req.Allow, req.Deny)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, snap)
}

func (s *Server) appendReview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Author string `json:"author"`
		Body   string `json:"body"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Author == "" || req.Body == "" {
		writeError(w, http.StatusBadRequest, "author and body are required")
		return
	}
	log, err := s.store.AppendReview(r.PathValue("id"), req.Author, req.Body)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSONResponse(w, http.StatusCreated, log)
}

func (s *Server) getReviews(w http.ResponseWriter, r *http.Request) {
	log, err := s.store.Reviews(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, log)
}

// execute accepts a raw handoff payload and runs the executor's strict
// schema check; incompatible payloads fall back without field guessing.
func (s *Server) execute(w http.ResponseWriter, r *http.Request) {
	var raw json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	result, err := Execute(raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSONResponse(w, http.StatusOK, result)
}
