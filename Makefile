.DEFAULT_GOAL := help

GO ?= go
BINARY := bin/mediathekviewweb$(shell $(GO) env GOEXE)

.PHONY: help build run fmt lint test vuln check snapshot clean download download-named

help:
	@printf '%s\n' \
		'build     Build the CLI in bin/' \
		'run       Run the CLI (ARGS="-query example")' \
		'fmt       Format Go source files' \
		'lint      Run golangci-lint' \
		'test      Run tests with race detection and coverage' \
		'vuln      Run govulncheck' \
		'check     Run lint, tests, and vulnerability scanning' \
		'snapshot  Build release archives without publishing' \
		'clean     Remove generated binaries and release archives' \
		'download  Download URLs from FILE using GNU parallel and curl' \
		'download-named  Download URL and title pairs from FILE'

build:
	$(GO) build -trimpath -o $(BINARY) ./cmd/mediathekviewweb

run:
	$(GO) run ./cmd/mediathekviewweb $(ARGS)

fmt:
	gofmt -w cmd

lint:
	golangci-lint run ./...

test:
	$(GO) test -race -cover ./...

vuln:
	govulncheck ./...

check: lint test vuln

snapshot:
	goreleaser release --snapshot --clean

clean:
	rm -rf -- bin dist
