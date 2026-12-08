COMPOSE := docker compose $(addprefix -f ,$(sort $(wildcard docker-compose*.yml)))

.PHONY: build run migrate fmt lint vuln test test-all check up down

build:
	CGO_ENABLED=0 go build -trimpath -o bin/app ./cmd

run:
	go run ./cmd worker

migrate:
	go run ./cmd migrate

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
	$(COMPOSE) up -d --wait

down:
	$(COMPOSE) down --volumes
