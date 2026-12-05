.PHONY: help run dev web build test lint docker

help:
	@echo "make run      run PingBuddy on :8080"
	@echo "make dev      run the dashboard with live reload on :5173 (needs make run too)"
	@echo "make web      build the dashboard into web/dist"
	@echo "make build    build the dashboard and the binary into bin/pingbuddy"
	@echo "make test     run the tests"
	@echo "make lint     gofmt and go vet"
	@echo "make docker   build the Docker image"

run:
	go run .

dev:
	cd web && npm install && npm run dev

web:
	cd web && npm ci && npm run build

build: web
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/pingbuddy .

test:
	go test ./...

lint:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "run gofmt -w ." && exit 1)
	go vet ./...

docker:
	docker build -t pingbuddy .
