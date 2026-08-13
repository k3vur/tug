BINARY_NAME := tug
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w \
	-X github.com/k3vur/tug/internal/version.Version=$(VERSION) \
	-X github.com/k3vur/tug/internal/version.Commit=$(COMMIT) \
	-X github.com/k3vur/tug/internal/version.Date=$(DATE)

.PHONY: build
build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY_NAME) .

.PHONY: install
install:
	CGO_ENABLED=0 go install -ldflags "$(LDFLAGS)" .

.PHONY: run
run: build
	./bin/$(BINARY_NAME)

.PHONY: clean
clean:
	rm -rf bin/

.PHONY: test
test:
	go test ./... -race -cover

.PHONY: lint
lint:
	golangci-lint run ./...

.PHONY: fmt
fmt:
	gofmt -w .

.PHONY: vet
vet:
	go vet ./...

.PHONY: check
check: fmt vet lint test
