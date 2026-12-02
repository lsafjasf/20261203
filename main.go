package main

import (
	"log"
	"net/http"
)

func main() {
	store := NewStore("data")

	// Seed the initial mapping version on first boot.
	var ms MappingStore
	if err := store.view("mappings", &ms); err != nil {
		log.Fatal(err)
	}
	if len(ms.Versions) == 0 {
		if err := store.put("mappings", seedMapping()); err != nil {
			log.Fatal(err)
		}
		log.Println("seeded mapping version 1")
	}

	srv := NewServer(store)
	mux := http.NewServeMux()
	mux.Handle("/api/", srv)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := ":8080"
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
