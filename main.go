package main

import (
	"log"
	"net/http"
)

func main() {
	store, err := NewStore("data")
	if err != nil {
		log.Fatal(err)
	}
	// Ensure an initial ranking exists; history is append-only from here.
	store.mu.Lock()
	if len(store.state.Rankings) == 0 {
		rk, err := computeRanking(store.state, "seed")
		if err != nil {
			store.mu.Unlock()
			log.Fatal(err)
		}
		store.state.Rankings = append(store.state.Rankings, rk)
		if err := store.saveLocked(); err != nil {
			store.mu.Unlock()
			log.Fatal(err)
		}
	}
	store.mu.Unlock()

	a := &api{store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", a.handleState)
	mux.HandleFunc("GET /api/rankings", a.handleRankings)
	mux.HandleFunc("POST /api/weights", a.handleWeights)
	mux.HandleFunc("POST /api/fx", a.handleFx)
	mux.HandleFunc("POST /api/conclusion", a.handleConclusion)
	mux.HandleFunc("POST /api/tie", a.handleTie)
	mux.HandleFunc("POST /api/snapshot", a.handleSnapshot)
	mux.Handle("GET /", http.FileServer(http.Dir("static")))

	log.Println("listening on http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
