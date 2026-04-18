GO ?= go
GOLANGCI_LINT ?= golangci-lint
BIN_DIR ?= bin
BIN ?= $(BIN_DIR)/pumble

.PHONY: build test fmt lint

build:
	mkdir -p $(BIN_DIR)
	$(GO) build -o $(BIN) ./cmd/pumble-cli

test:
	$(GO) test ./...

fmt:
	$(GO) fmt ./...

lint:
	$(GOLANGCI_LINT) run
