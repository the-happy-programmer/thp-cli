# make dev   builds ./thp pointing at http://localhost:3000 (THP_API_URL still overrides)
# make build builds ./thp pointing at https://thehappyprogrammer.com
# make test  runs the tests (both builds)
# make lint  runs gofmt, go vet, staticcheck and govulncheck, as CI does

PKG     := github.com/the-happy-programmer/thp-cli
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X $(PKG)/internal/cli.Version=$(VERSION)

STATICCHECK := honnef.co/go/tools/cmd/staticcheck@v0.8.2
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.11.0

.PHONY: dev build test lint

dev:
	go build -tags dev -ldflags "$(LDFLAGS)" -o thp ./cmd/thp

build:
	go build -ldflags "$(LDFLAGS)" -o thp ./cmd/thp

test:
	go test ./...
	go test -tags dev ./...

lint:
	@unformatted="$$(gofmt -l .)"; if [ -n "$$unformatted" ]; then echo "$$unformatted"; exit 1; fi
	go vet ./...
	go vet -tags dev ./...
	go run $(STATICCHECK) ./...
	go run $(GOVULNCHECK) ./...
