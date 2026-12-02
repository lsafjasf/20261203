.PHONY: seed run run-8080 test race vet fmt demo build

seed:
	go run ./cmd/seeddata -dir data

run:
	go run ./cmd/server -addr :18080 -data data

run-8080:
	ADDR=:8080 go run ./cmd/server -addr :8080 -data data

build:
	go build -o bin/prapproval-server ./cmd/server

test:
	go test -count=1 ./...

race:
	go test -race -count=1 ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

demo:
	bash scripts/demo.sh 18080
