.PHONY: build test run fmt

build:
	go build -trimpath -ldflags "-s -w" -o bin/sigao ./cmd/sigao

test:
	go test ./...

run:
	go run ./cmd/sigao serve

fmt:
	gofmt -w cmd internal web
