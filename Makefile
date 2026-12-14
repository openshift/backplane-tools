BUILDFLAGS ?=
unexport GOFLAGS

BASE_DIR=$(shell pwd)
BIN_DIR=${BASE_DIR}/bin

.DEFAULT_GOAL := all
.PHONY: all
all: vet fmt mod lint test build

.PHONY: fmt
fmt:
	@echo "gofmt"
	@gofmt -w -s .

OS := $(shell go env GOOS | sed 's/[a-z]/\U&/')
ARCH := $(shell go env GOARCH)

GORELEASER_VERSION="v2.20.6"
GOLANGCI_LINT_VERSION="v2.15.0"

.PHONY: download-goreleaser
download-goreleaser:
	GOBIN=${BIN_DIR} go install github.com/goreleaser/goreleaser/v2@${GORELEASER_VERSION}

.PHONY: download-golangci-lint
download-golangci-lint:
	GOBIN=${BIN_DIR} go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@${GOLANGCI_LINT_VERSION}

SINGLE_TARGET ?= false

# Need to use --snapshot here because the goReleaser
# requires more git info that is provided in Prow's clone.
# Snapshot allows the build without validation of the
# repository itself
.PHONY: build
build: download-goreleaser
	${BIN_DIR}/goreleaser build --clean --snapshot --single-target=${SINGLE_TARGET}

.PHONY: release
release:
	${BIN_DIR}/goreleaser release --clean

.PHONY: vet
vet:
	go vet ${BUILDFLAGS} ./...

.PHONY: mod
mod:
	go mod tidy

.PHONY: test
test:
	go test ${BUILDFLAGS} ./...

.PHONY: lint
lint: download-golangci-lint
	GOLANGCI_LINT_CACHE=$(shell mktemp -d) ${BIN_DIR}/golangci-lint run

SCAN_GOOS ?= $(shell go env GOOS)
SCAN_GOARCH ?= $(shell go env GOARCH)
# Build the scanners for the host, then analyze the requested release target.
SCAN_RUN = GOOS= GOARCH= go run -exec 'env CGO_ENABLED=0 GOOS=$(SCAN_GOOS) GOARCH=$(SCAN_GOARCH)'

.PHONY: scan-sast
scan-sast:
	$(SCAN_RUN) github.com/securego/gosec/v2/cmd/gosec@v2.30.0 -quiet -fmt=golint ./...

.PHONY: scan-sca
scan-sca:
	$(SCAN_RUN) golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

.PHONY: coverage
coverage:
	hack/codecov.sh
