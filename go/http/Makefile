.PHONY: build run migrate rollback fmt lint vuln test test-all check up down

build:
	CGO_ENABLED=0 go build -trimpath -o bin/app ./cmd

run:
	go run ./cmd serve

migrate:
	go run ./cmd migrate

rollback:
	go run ./cmd rollback

fmt:
	golangci-lint fmt ./...

lint:
	golangci-lint run ./...

vuln:
	go tool govulncheck ./...

test:
	go test -race -short ./...

test-all:
	go test -race -count=1 ./...

check: lint vuln test-all

up:
	docker compose up -d --wait

down:
	docker compose down --volumes
