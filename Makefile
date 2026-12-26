GO      ?= go
# Versione da VERSION e dai commit (scripts/version.sh); "-dirty" con
# modifiche non committate.
VERSION ?= $(shell scripts/version.sh 2>/dev/null || echo dev)$(shell git diff --quiet HEAD 2>/dev/null || echo -dirty)
PKG_VERSION ?=
LDFLAGS := -X main.version=$(VERSION)

.PHONY: run build test lint spike-video package icon version clean

## version: stampa versione e numero di build
version:
	@v=$$(scripts/version.sh) && b=$$(scripts/version.sh --build) && echo "$$v (build $$b)"

## run: avvia l'applicazione
run:
	$(GO) run -ldflags "$(LDFLAGS)" ./cmd/cueblaster

## build: compila in bin/
build:
	$(GO) build -ldflags "$(LDFLAGS)" -o bin/cueblaster ./cmd/cueblaster

## test: esegue tutti i test
test:
	$(GO) test ./...

## lint: golangci-lint se installato, altrimenti go vet
lint:
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run; else echo "golangci-lint non installato: uso go vet"; $(GO) vet ./...; fi

## spike-video: prototipo video di M0 (FILE=percorso del video o dell'immagine)
spike-video:
	$(GO) run ./cmd/spike-video "$(FILE)"

## package: pacchetto per il sistema corrente in dist/ (VERSION=x.y.z per sceglierla, VLC_DIR=… per libVLC)
package:
	scripts/package.sh $(PKG_VERSION)

## icon: rigenera cmd/cueblaster/Icon.png da assets/icon.svg
icon:
	$(GO) run ./tools/mkicon

clean:
	rm -rf bin dist
