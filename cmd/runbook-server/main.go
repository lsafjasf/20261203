package main

import (
	"flag"
	"log"
	"net/http"

	"runbook/internal/runbook"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataDir := flag.String("data", "data", "data dir")
	webDir := flag.String("web", "web", "static web dir")
	flag.Parse()

	store := runbook.NewStore(*dataDir)
	mock := runbook.NewMock(*dataDir + "/mock")
	srv := runbook.NewServer(store, mock, *webDir)

	log.Printf("runbook server listening on http://localhost%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, srv.Handler()))
}
