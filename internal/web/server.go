// Package web serves the native HTML/JavaScript summary page and its
// JSON API using only the Go standard library.
package web

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"

	"codesum/internal/model"
	"codesum/internal/store"
)

//go:embed static
var staticFS embed.FS

// Server bundles the JSON store with the HTTP routes.
type Server struct {
	store *store.Store
	state *model.State
}

// New wires the store into an HTTP handler.
func New(st *store.Store, state *model.State) *Server {
	return &Server{store: st, state: state}
}

// Handler returns the full mux used by the CLI server command.
func (s *Server) Handler() (http.Handler, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/summaries", s.handleSummaries)
	mux.HandleFunc("GET /api/summaries/{id}", s.handleSummary)
	mux.HandleFunc("GET /api/commits", s.handleCommits)
	mux.HandleFunc("GET /api/reviews", s.handleListReviews)
	mux.HandleFunc("GET /api/reviews/{id}", s.handleGetReview)
	mux.HandleFunc("PUT /api/reviews/{id}", s.handlePutReview)
	mux.HandleFunc("POST /api/reviews/{id}/comments", s.handleComment)

	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, err
	}
	mux.Handle("GET /", http.FileServer(http.FS(sub)))
	return mux, nil
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.state)
}

func (s *Server) handleSummaries(w http.ResponseWriter, r *http.Request) {
	summaries, err := s.store.ListSummaries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, summaries)
}

func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := s.store.LoadSummary(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, summary)
}

func (s *Server) handleCommits(w http.ResponseWriter, r *http.Request) {
	type commitView struct {
		Order   []string                       `json:"order"`
		Records map[string]*model.CommitRecord `json:"records"`
	}
	writeJSON(w, commitView{Order: s.state.Order, Records: s.state.Commits})
}

func (s *Server) handleListReviews(w http.ResponseWriter, r *http.Request) {
	doc, err := s.store.ListReviews()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, doc)
}

func (s *Server) handleGetReview(w http.ResponseWriter, r *http.Request) {
	review, ok, err := s.store.GetReview(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeJSON(w, &model.Review{FileID: r.PathValue("id")})
		return
	}
	writeJSON(w, review)
}

type reviewPayload struct {
	Confirmed  *bool    `json:"confirmed"`
	Paragraphs []string `json:"paragraphs"`
}

func (s *Server) handlePutReview(w http.ResponseWriter, r *http.Request) {
	fileID := r.PathValue("id")
	var payload reviewPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	review, err := s.store.UpsertReview(fileID, func(review *model.Review) {
		if payload.Confirmed != nil {
			review.Confirmed = *payload.Confirmed
		}
		if payload.Paragraphs != nil {
			review.Paragraphs = payload.Paragraphs
		}
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, review)
}

type commentPayload struct {
	Text   string `json:"text"`
	Author string `json:"author"`
}

func (s *Server) handleComment(w http.ResponseWriter, r *http.Request) {
	fileID := r.PathValue("id")
	var payload commentPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if payload.Text == "" {
		writeError(w, http.StatusBadRequest, errEmptyComment)
		return
	}
	review, err := s.store.UpsertReview(fileID, func(review *model.Review) {
		review.Comments = append(review.Comments, model.Comment{
			Text:      payload.Text,
			Author:    payload.Author,
			CreatedAt: nowUTC(),
		})
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, review)
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}
