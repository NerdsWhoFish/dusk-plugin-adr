BIN := dusk-plugin-adr
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

.PHONY: build check test vet nocgo live clean

build:
	go build -ldflags '$(LDFLAGS)' -o bin/$(BIN) ./cmd/$(BIN)

check: vet nocgo test

vet:
	go vet ./...

# Enforces the no-cgo rule. A cgo dependency arrives transitively and unnoticed,
# and this build is what makes it fail loudly instead.
nocgo:
	CGO_ENABLED=0 go build ./...

test:
	go test -race ./...

# Against real GitHub, read only. It reads a public repository's decision
# records and reports what the conformance check finds, which is the one thing
# no fixture can prove: that a corpus in the wild parses.
live:
	ADR_LIVE_REPOSITORY=$(ADR_LIVE_REPOSITORY) go test -run TestLive -v ./pkg/github

clean:
	rm -rf bin
