.PHONY: run test fmt check

run:
	go run ./cmd/server

test:
	go test ./...

fmt:
	gofmt -w cmd internal web

check: fmt
	go vet ./...
	go test ./...
	node --check web/app.js
