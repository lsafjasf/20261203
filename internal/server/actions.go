package server

import (
	"errors"
	"net/http"

	"docguard/internal/model"
	"docguard/internal/store"
)

type reviewRequest struct {
	Reviewer string `json:"reviewer"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

type releaseRequest struct {
	Operator string `json:"operator"`
	Reason   string `json:"reason"`
}

// handleReview records a manual approved/rejected decision. The record remains
// isolated until an explicit release; both reviewer and timestamp are kept.
func (s *Server) handleReview(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req reviewRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Reviewer == "" || req.Reason == "" {
		writeError(w, http.StatusBadRequest, "reviewer and reason are required")
		return
	}
	if req.Decision != model.ReviewApproved && req.Decision != model.ReviewRejected {
		writeError(w, http.StatusBadRequest, "decision must be approved or rejected")
		return
	}

	rec, err := s.Store.Mutate(id, func(rec *model.Record) error {
		if rec.Status != model.StatusQuarantined {
			return errors.New("only quarantined records can be reviewed; current status=" + rec.Status)
		}
		ts := nowRFC3339()
		rec.Review = &model.Review{
			At:       ts,
			Reviewer: req.Reviewer,
			Decision: req.Decision,
			Reason:   req.Reason,
		}
		if req.Decision == model.ReviewRejected {
			rec.Status = model.StatusRejected
		}
		rec.UpdatedAt = ts
		rec.Audit = append(rec.Audit, model.AuditEntry{
			At:       ts,
			Action:   "reviewed",
			Operator: req.Reviewer,
			Detail:   req.Decision + ": " + req.Reason,
		})
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "record not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

// handleRelease lifts isolation. An approved review is required first; the
// operator, timestamp and release reason are persisted for the audit trail.
func (s *Server) handleRelease(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req releaseRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Operator == "" || req.Reason == "" {
		writeError(w, http.StatusBadRequest, "operator and reason are required")
		return
	}

	rec, err := s.Store.Mutate(id, func(rec *model.Record) error {
		if rec.Review == nil || rec.Review.Decision != model.ReviewApproved {
			return errors.New("release requires an approved review first")
		}
		if rec.Status == model.StatusReleased {
			return errors.New("record is already released")
		}
		ts := nowRFC3339()
		rec.Status = model.StatusReleased
		rec.Release = &model.Release{At: ts, Operator: req.Operator, Reason: req.Reason}
		rec.UpdatedAt = ts
		rec.Audit = append(rec.Audit, model.AuditEntry{
			At:       ts,
			Action:   "released",
			Operator: req.Operator,
			Detail:   req.Reason,
		})
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "record not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

// handleMemory returns the locally derived memory candidate with both the
// source-trust and instruction-boundary verdicts.
func (s *Server) handleMemory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rec, err := s.Store.Get(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "record not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.Mem.Build(rec.Source, rec.Content))
}
