package api

import (
	"net/http"
	"strings"

	"github.com/lsafjasf/auditserver/internal/domain"
	"github.com/lsafjasf/auditserver/internal/mask"
	"github.com/lsafjasf/auditserver/internal/service"
)

func (s *Server) listApplications(w http.ResponseWriter, r *http.Request) {
	conflictOnly := r.URL.Query().Get("conflict") == "true"
	apps := s.svc.ListApplications(conflictOnly)
	role := role(r)
	out := make([]any, 0, len(apps))
	for _, app := range apps {
		masked := mask.MaskApplication(role, app)
		out = append(out, map[string]any{
			"applicationId":   masked.ApplicationID,
			"identityKey":     maskIdentity(role, app.IdentityKey),
			"submissionCount": len(masked.SubmissionIDs),
			"firstSubmitAt":   masked.FirstSubmitAt,
			"lastSubmitAt":    masked.LastSubmitAt,
			"status":          masked.Status,
			"currentRound":    masked.CurrentRound,
			"version":         masked.Version,
			"hasConflict":     hasConflict(masked),
			"confirmedFields": countConfirmed(masked),
			"totalFields":     len(masked.Fields),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"role": role, "applications": out})
}

func (s *Server) getApplication(w http.ResponseWriter, r *http.Request) {
	app, err := s.svc.GetApplication(r.PathValue("id"))
	if err != nil {
		mapServiceError(w, err)
		return
	}
	role := role(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"role":        role,
		"application": withMaskedIdentity(role, mask.MaskApplication(role, app)),
	})
}

func (s *Server) getInsights(w http.ResponseWriter, r *http.Request) {
	insights, err := s.svc.Insights(r.PathValue("id"))
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"insights": insights})
}

func (s *Server) confirmField(w http.ResponseWriter, r *http.Request) {
	var req service.ConfirmRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req.ApplicationID = r.PathValue("id")
	app, err := s.svc.ConfirmField(req)
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"application": mask.MaskApplication(role(r), app),
	})
}

func (s *Server) submitDecision(w http.ResponseWriter, r *http.Request) {
	var req service.DecisionRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req.ApplicationID = r.PathValue("id")
	app, err := s.svc.SubmitDecision(req)
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"application": mask.MaskApplication(role(r), app),
	})
}

func (s *Server) supplement(w http.ResponseWriter, r *http.Request) {
	var req service.SupplementRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req.ApplicationID = r.PathValue("id")
	app, err := s.svc.Supplement(req)
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"application": mask.MaskApplication(role(r), app),
	})
}

func (s *Server) listMaterials(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"materials": s.svc.ListMaterials()})
}

func (s *Server) withdraw(w http.ResponseWriter, r *http.Request) {
	var req service.WithdrawRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	state, err := s.svc.Withdraw(req)
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"withdrawn":            req.MaterialID,
		"affectedApplications": affectedIDs(state),
	})
}

func hasConflict(app domain.MergedApplication) bool {
	for _, f := range app.Fields {
		if f.Conflicting {
			return true
		}
	}
	return false
}

func countConfirmed(app domain.MergedApplication) int {
	n := 0
	for _, f := range app.Fields {
		if f.Confirmed {
			n++
		}
	}
	return n
}

func affectedIDs(state domain.State) []string {
	ids := make([]string, 0)
	for _, app := range state.Applications {
		for _, c := range app.Conclusions {
			if c.Stale {
				ids = append(ids, app.ApplicationID)
				break
			}
		}
	}
	return ids
}

// maskIdentity 处理 "id_card:xxx" / "phone:xxx" 形式的复合身份键。
func maskIdentity(role, identityKey string) string {
	parts := strings.SplitN(identityKey, ":", 2)
	if len(parts) != 2 {
		return identityKey
	}
	field := parts[0]
	if field == "id_card" || field == "phone" {
		return field + ":" + mask.MaskField(role, field, parts[1])
	}
	return identityKey
}

func withMaskedIdentity(role string, app domain.MergedApplication) domain.MergedApplication {
	app.IdentityKey = maskIdentity(role, app.IdentityKey)
	return app
}
