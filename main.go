package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"os"
)

//go:embed schema.json web/*
var assets embed.FS

func main() {
	logger := log.New(os.Stderr, "assistant: ", log.LstdFlags|log.LUTC)
	schemaData, err := assets.ReadFile("schema.json")
	if err != nil {
		logger.Fatalf("read embedded schema: %v", err)
	}
	var schema Schema
	if err := json.Unmarshal(schemaData, &schema); err != nil {
		logger.Fatalf("decode schema: %v", err)
	}
	schemaIndex, err := NewSchemaIndex(schema)
	if err != nil {
		logger.Fatalf("validate schema: %v", err)
	}
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}
	store, err := NewStore(dataDir)
	if err != nil {
		logger.Fatalf("initialize store: %v", err)
	}
	service := NewService(store, schemaIndex)
	if err := service.EnsureDemo(); err != nil {
		logger.Fatalf("seed demo draft: %v", err)
	}
	webFS, err := fs.Sub(assets, "web")
	if err != nil {
		logger.Fatalf("open embedded web assets: %v", err)
	}
	address := os.Getenv("ADDR")
	if address == "" {
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
		address = ":" + port
	}
	handler := NewServer(service, schemaIndex, webFS, logger)
	if err := runServer(address, handler, logger); err != nil {
		logger.Fatalf("server stopped: %v", err)
	}
	fmt.Fprintln(os.Stdout, "application assistant stopped")
}
