.PHONY: run run-api seed vet test test-race build fmt clean

DATABASE_PATH ?= ./data/factory_campus.db
PORT ?= 8080

run:
	PORT=$(PORT) DATABASE_PATH=$(DATABASE_PATH) go run ./cmd/server

run-api:
	PORT=$(PORT) DATABASE_PATH=$(DATABASE_PATH) go run ./cmd/api

seed:
	DATABASE_PATH=$(DATABASE_PATH) go run ./cmd/seed

vet:
	go vet ./...

test:
	go test -count=1 ./...

test-race:
	go test -race -count=1 ./...

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -o bin/factory-api ./cmd/server
	CGO_ENABLED=0 go build -o bin/factory-seed ./cmd/seed

fmt:
	gofmt -w .

clean:
	rm -rf bin/ data/
