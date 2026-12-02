package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"errortexts/internal/mocknote"
	"errortexts/internal/store"
)

type processRequest struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

func (s *Server) listProcesses(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Store.ListProcesses())
}

func (s *Server) createProcess(w http.ResponseWriter, r *http.Request) {
	var req processRequest
	if !decode(w, r, &req) {
		return
	}
	process, err := s.Store.CreateProcess(req.ID, req.Name, req.Description)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, process)
}

func (s *Server) updateProcess(w http.ResponseWriter, r *http.Request) {
	var req processRequest
	if !decode(w, r, &req) {
		return
	}
	process, err := s.Store.UpdateProcess(r.PathValue("processId"), req.Name, req.Description, req.Reason)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, process)
}

type errorCodeRequest struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

func (s *Server) listErrorCodes(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Store.ListErrorCodes())
}

func (s *Server) createErrorCode(w http.ResponseWriter, r *http.Request) {
	var req errorCodeRequest
	if !decode(w, r, &req) {
		return
	}
	ec, err := s.Store.CreateErrorCode(req.Code, req.Name)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, ec)
}

func (s *Server) listEntries(w http.ResponseWriter, r *http.Request) {
	entries := s.Store.ListEntries()
	q := r.URL.Query()
	filtered := make([]any, 0, len(entries))
	for i := range entries {
		e := entries[i]
		if code := q.Get("errorCode"); code != "" && e.ErrorCode != code {
			continue
		}
		if pid := q.Get("processId"); pid != "" && e.ProcessID != pid {
			continue
		}
		if loc := q.Get("locale"); loc != "" && e.Locale != loc {
			continue
		}
		if q.Get("needsReview") == "true" && !e.NeedsReview {
			continue
		}
		filtered = append(filtered, e)
	}
	writeJSON(w, http.StatusOK, filtered)
}

func (s *Server) createEntry(w http.ResponseWriter, r *http.Request) {
	var in store.EntryInput
	if !decode(w, r, &in) {
		return
	}
	entry, err := s.Store.CreateEntry(in)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, entry)
}

func (s *Server) getEntry(w http.ResponseWriter, r *http.Request) {
	entry, err := s.Store.GetEntry(r.PathValue("id"))
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) manualUpdateEntry(w http.ResponseWriter, r *http.Request) {
	var in store.EntryInput
	if !decode(w, r, &in) {
		return
	}
	editedBy := r.Header.Get("X-Edited-By")
	entry, err := s.Store.ManualUpdate(r.PathValue("id"), in, editedBy)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) publishEntry(w http.ResponseWriter, r *http.Request) {
	entry, err := s.Store.Publish(r.PathValue("id"), r.Header.Get("X-Edited-By"))
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) archiveEntry(w http.ResponseWriter, r *http.Request) {
	entry, err := s.Store.Archive(r.PathValue("id"), r.Header.Get("X-Edited-By"))
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

type portRequest struct {
	TargetVersion int `json:"targetVersion"`
}

func (s *Server) portEntry(w http.ResponseWriter, r *http.Request) {
	var req portRequest
	if !decode(w, r, &req) {
		return
	}
	entry, err := s.Store.PortToVersion(r.PathValue("id"), req.TargetVersion, r.Header.Get("X-Edited-By"))
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, entry)
}

func (s *Server) clearReview(w http.ResponseWriter, r *http.Request) {
	entry, err := s.Store.ClearReviewFlag(r.PathValue("id"))
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) candidates(w http.ResponseWriter, r *http.Request) {
	entry, err := s.Store.GetEntry(r.PathValue("id"))
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	processName := entry.ProcessID
	if current, err := s.Store.CurrentProcessVersion(entry.ProcessID); err == nil {
		processName = current.Name
	}
	writeJSON(w, http.StatusOK, mocknote.Generate(entry, processName))
}

func (s *Server) batchUpdate(w http.ResponseWriter, r *http.Request) {
	var in store.BatchInput
	if !decode(w, r, &in) {
		return
	}
	result, err := s.Store.BatchUpdate(in)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) reviewQueue(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Store.ReviewQueue(r.URL.Query().Get("processId")))
}

func (s *Server) resolve(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	version, err := strconv.Atoi(q.Get("processVersion"))
	if err != nil || version <= 0 {
		writeError(w, http.StatusBadRequest, errors.New("processVersion must be a positive integer"))
		return
	}
	result, chain, err := s.Store.Resolve(
		q.Get("errorCode"), q.Get("processId"), version, q.Get("locale"),
	)
	if err != nil {
		writeJSON(w, statusFor(err), map[string]any{
			"error":          err.Error(),
			"localeChain":    chain,
			"processVersion": version,
		})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) listChangelog(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Store.ListChangelog())
}
