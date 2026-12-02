package server

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed all:webassets
var webAssets embed.FS

func (s *Server) routes() {
	s.Mux.HandleFunc("POST /api/documents", s.handleIngest)
	s.Mux.HandleFunc("GET /api/records", s.handleList)
	s.Mux.HandleFunc("GET /api/records/{id}", s.handleGet)
	s.Mux.HandleFunc("POST /api/records/{id}/review", s.handleReview)
	s.Mux.HandleFunc("POST /api/records/{id}/release", s.handleRelease)
	s.Mux.HandleFunc("GET /api/records/{id}/memory", s.handleMemory)

	sub, err := fs.Sub(webAssets, "webassets")
	if err != nil {
		panic(err)
	}
	s.Mux.Handle("GET /", http.FileServer(http.FS(sub)))
}
