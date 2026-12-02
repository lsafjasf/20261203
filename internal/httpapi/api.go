// Package httpapi exposes the service over a JSON HTTP API and serves the
// native HTML/JavaScript frontend. It uses only the Go standard library.
package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"storycards/internal/service"
)

type API struct {
	svc *service.Service
}

func New(svc *service.Service) *API {
	return &API{svc: svc}
}

// Handler wires every route. Method patterns require Go 1.24+ serve mux.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/issues", a.listIssues)
	mux.HandleFunc("POST /api/issues", a.ingestIssue)
	mux.HandleFunc("GET /api/issues/{id}", a.getIssue)
	mux.HandleFunc("GET /api/roles", a.listRoles)

	mux.HandleFunc("GET /api/cards", a.listCards)
	mux.HandleFunc("POST /api/cards/convert", a.convert)
	mux.HandleFunc("POST /api/candidates", a.candidates)
	mux.HandleFunc("GET /api/cards/{id}", a.getCard)
	mux.HandleFunc("PATCH /api/cards/{id}", a.updateCard)
	mux.HandleFunc("POST /api/cards/{id}/confirm-owner", a.confirmOwner)
	mux.HandleFunc("POST /api/cards/{id}/split", a.splitCard)

	mux.HandleFunc("GET /api/cards/{id}/questions", a.listQuestions)
	mux.HandleFunc("POST /api/cards/{id}/questions", a.addQuestion)
	mux.HandleFunc("POST /api/questions/{id}/resolve", a.resolveQuestion)

	mux.HandleFunc("GET /api/cards/{id}/conflicts", a.listConflicts)
	mux.HandleFunc("POST /api/conflicts/{id}/resolve", a.resolveConflict)

	mux.Handle("GET /", http.FileServer(http.Dir(a.svc.StaticDir())))
	return logging(mux)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write response: %v", err)
	}
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func mapError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrIssueNotFound), errors.Is(err, service.ErrCardNotFound),
		errors.Is(err, service.ErrConflictMissing):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrOwnerLocked):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrEmptySelection), errors.Is(err, service.ErrSplitTooSmall):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}
