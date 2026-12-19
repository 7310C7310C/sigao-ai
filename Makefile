COMMIT := $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
TREE := $(shell git rev-parse HEAD^{tree} 2>/dev/null || echo unknown)
LDFLAGS := -s -w -X main.BuildCommit=$(COMMIT) -X main.BuildTree=$(TREE)

.PHONY: build test run fmt perf-gate

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/sigao ./cmd/sigao

test:
	go test ./...

run:
	go run ./cmd/sigao serve

fmt:
	gofmt -w cmd internal web

perf-gate:
	python3 deploy/perf_gate.py --base https://sigao.app --release-dir /var/www/sigao/current --browser --strict
