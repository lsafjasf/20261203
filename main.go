package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	store, err := OpenStore("data")
	if err != nil {
		log.Fatalf("打开存储失败: %v", err)
	}
	srv := &Server{engine: NewEngine(store), store: store}
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, srv.routes()))
}
