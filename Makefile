.PHONY: help run build test lint docker

help:
	@echo "make run      run PingBuddy on :8080"
	@echo "make build    build the binary into bin/pingbuddy"
	@echo "make test     run the tests"
	@echo "make lint     gofmt and go vet"
	@echo "make docker   build the Docker image"

run:
	go run .

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/pingbuddy .

test:
	go test ./...

lint:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "run gofmt -w ." && exit 1)
	go vet ./...

docker:
	docker build -t pingbuddy .
