package httpapi

import (
	"net/http"

	"storycards/internal/domain"
	"storycards/internal/service"
)

type ingestPayload struct {
	StableID    string                      `json:"stableId"`
	Channel     string                      `json:"channel"`
	Version     int                         `json:"version"`
	Title       string                      `json:"title"`
	Description string                      `json:"description"`
	Reporter    string                      `json:"reporter"`
	Acceptance  []domain.AcceptanceCriteria `json:"acceptance"`
}

func (a *API) listRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := a.svc.ListRoles()
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, roles)
}

func (a *API) listIssues(w http.ResponseWriter, r *http.Request) {
	issues, err := a.svc.ListIssues()
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, issues)
}

func (a *API) getIssue(w http.ResponseWriter, r *http.Request) {
	issue, err := a.svc.GetIssue(r.PathValue("id"))
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, issue)
}

func (a *API) ingestIssue(w http.ResponseWriter, r *http.Request) {
	var payload ingestPayload
	if !decode(w, r, &payload) {
		return
	}
	issue, created, err := a.svc.IngestIssue(domain.IssueVersion{
		Version:     payload.Version,
		Title:       payload.Title,
		Description: payload.Description,
		Reporter:    payload.Reporter,
		Acceptance:  payload.Acceptance,
	}, payload.StableID, payload.Channel)
	if err != nil {
		mapError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"issue": issue, "created": created})
}

func (a *API) listCards(w http.ResponseWriter, r *http.Request) {
	cards, err := a.svc.ListCards()
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cards)
}

func (a *API) getCard(w http.ResponseWriter, r *http.Request) {
	card, err := a.svc.GetCard(r.PathValue("id"))
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, card)
}

func (a *API) convert(w http.ResponseWriter, r *http.Request) {
	var req service.ConvertRequest
	if !decode(w, r, &req) {
		return
	}
	card, err := a.svc.ConvertToCard(req)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, card)
}

type candidatesPayload struct {
	IssueIDs []string `json:"issueIds"`
}

func (a *API) candidates(w http.ResponseWriter, r *http.Request) {
	var payload candidatesPayload
	if !decode(w, r, &payload) {
		return
	}
	result, err := a.svc.Candidates(payload.IssueIDs)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *API) updateCard(w http.ResponseWriter, r *http.Request) {
	var draft service.CardDraft
	if !decode(w, r, &draft) {
		return
	}
	card, err := a.svc.ApplyDraft(r.PathValue("id"), draft)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, card)
}

type ownerPayload struct {
	Owner string `json:"owner"`
}

func (a *API) confirmOwner(w http.ResponseWriter, r *http.Request) {
	var payload ownerPayload
	if !decode(w, r, &payload) {
		return
	}
	card, err := a.svc.ConfirmOwner(r.PathValue("id"), payload.Owner)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, card)
}

func (a *API) splitCard(w http.ResponseWriter, r *http.Request) {
	var req service.SplitRequest
	if !decode(w, r, &req) {
		return
	}
	cards, err := a.svc.Split(r.PathValue("id"), req)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, cards)
}

func (a *API) listQuestions(w http.ResponseWriter, r *http.Request) {
	items, err := a.svc.ListOpenQuestions(r.PathValue("id"))
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

type questionPayload struct {
	Text string `json:"text"`
}

func (a *API) addQuestion(w http.ResponseWriter, r *http.Request) {
	var payload questionPayload
	if !decode(w, r, &payload) {
		return
	}
	item, err := a.svc.AddOpenQuestion(r.PathValue("id"), payload.Text)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (a *API) resolveQuestion(w http.ResponseWriter, r *http.Request) {
	if err := a.svc.ResolveOpenQuestion(r.PathValue("id")); err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"resolved": true})
}

func (a *API) listConflicts(w http.ResponseWriter, r *http.Request) {
	items, err := a.svc.ListConflicts(r.PathValue("id"))
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (a *API) resolveConflict(w http.ResponseWriter, r *http.Request) {
	if err := a.svc.ResolveConflict(r.PathValue("id")); err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"resolved": true})
}
