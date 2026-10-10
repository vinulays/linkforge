
.PHONY: run build test fmt vet check db-up db-down tidy

run:
	go run ./cmd/api

build:
	mkdir -p bin
	go build -o bin/linkforge ./cmd/api

test:
	go test ./...

fmt:
	go fmt ./...

vet:
	go vet ./...

check: fmt vet test

tidy:
	go mod tidy

db-up:
	docker compose up -d

db-down:
	docker compose down