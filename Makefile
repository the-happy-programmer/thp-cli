# make dev   builds ./thp pointing at http://localhost:3000 (THP_API_URL still overrides)
# make build builds ./thp pointing at https://thehappyprogrammer.com
# make test  runs the tests (both builds)

PKG     := github.com/the-happy-programmer/thp-cli
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X $(PKG)/internal/cli.Version=$(VERSION)

.PHONY: dev build test

dev:
	go build -tags dev -ldflags "$(LDFLAGS)" -o thp ./cmd/thp

build:
	go build -ldflags "$(LDFLAGS)" -o thp ./cmd/thp

test:
	go test ./...
	go test -tags dev ./...
