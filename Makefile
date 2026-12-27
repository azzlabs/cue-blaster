GO      ?= go
# Version from VERSION and the commits (scripts/version.sh); "-dirty" with
# uncommitted changes.
VERSION ?= $(shell scripts/version.sh 2>/dev/null || echo dev)$(shell git diff --quiet HEAD 2>/dev/null || echo -dirty)
PKG_VERSION ?=
LDFLAGS := -X main.version=$(VERSION)

.PHONY: run build test lint spike-video package icon notices version clean

## version: print version and build number
version:
	@v=$$(scripts/version.sh) && b=$$(scripts/version.sh --build) && echo "$$v (build $$b)"

## run: start the application
run:
	$(GO) run -ldflags "$(LDFLAGS)" ./cmd/cueblaster

## build: build into bin/
build:
	$(GO) build -ldflags "$(LDFLAGS)" -o bin/cueblaster ./cmd/cueblaster

## test: run all tests
test:
	$(GO) test ./...

## lint: golangci-lint if installed, otherwise go vet
lint:
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run; else echo "golangci-lint not installed: using go vet"; $(GO) vet ./...; fi

## spike-video: M0 video prototype (FILE=path of the video or image)
spike-video:
	$(GO) run ./cmd/spike-video "$(FILE)"

## package: package for the current system in dist/ (VERSION=x.y.z to choose it, VLC_DIR=… for libVLC)
package:
	scripts/package.sh $(PKG_VERSION)

## icon: regenerate cmd/cueblaster/Icon.png from assets/icon.svg
icon:
	$(GO) run ./tools/mkicon

## notices: regenerate THIRD-PARTY-NOTICES.txt (after changing go.mod)
notices:
	scripts/third-party-notices.sh

clean:
	rm -rf bin dist
