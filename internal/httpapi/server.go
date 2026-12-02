// Package httpapi exposes the error-text catalog over HTTP using only the
// Go standard library. The single-page editor is served from embedded
// native HTML/JavaScript assets (no framework, no build step).
package httpapi

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"

	"errortexts/internal/store"
)

//go:embed all:web_assets
var assets embed.FS

// Server wires the JSON store to HTTP handlers.
type Server struct {
	Store *store.Store
}

// NewServer builds the handler tree.
func NewServer(st *store.Store) http.Handler {
	s := &Server{Store: st}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/processes", s.listProcesses)
	mux.HandleFunc("POST /api/processes", s.createProcess)
	mux.HandleFunc("POST /api/processes/{processId}/versions", s.updateProcess)

	mux.HandleFunc("GET /api/error-codes", s.listErrorCodes)
	mux.HandleFunc("POST /api/error-codes", s.createErrorCode)

	mux.HandleFunc("GET /api/entries", s.listEntries)
	mux.HandleFunc("POST /api/entries", s.createEntry)
	mux.HandleFunc("GET /api/entries/{id}", s.getEntry)
	mux.HandleFunc("PUT /api/entries/{id}", s.manualUpdateEntry)
	mux.HandleFunc("POST /api/entries/{id}/publish", s.publishEntry)
	mux.HandleFunc("POST /api/entries/{id}/archive", s.archiveEntry)
	mux.HandleFunc("POST /api/entries/{id}/port", s.portEntry)
	mux.HandleFunc("POST /api/entries/{id}/clear-review", s.clearReview)
	mux.HandleFunc("GET /api/entries/{id}/candidates", s.candidates)

	mux.HandleFunc("POST /api/batch", s.batchUpdate)
	mux.HandleFunc("GET /api/review-queue", s.reviewQueue)
	mux.HandleFunc("GET /api/resolve", s.resolve)
	mux.HandleFunc("GET /api/changelog", s.listChangelog)

	static, err := fs.Sub(assets, "web_assets")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /", http.FileServerFS(static))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, store.ErrConflict):
		return http.StatusConflict
	case errors.Is(err, store.ErrNoSameVersion):
		return http.StatusConflict
	default:
		return http.StatusBadRequest
	}
}
