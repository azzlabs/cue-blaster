GO      ?= go
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

.PHONY: run build test lint spike-video package clean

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

## package: pacchetti per macOS, Windows e Linux (milestone M7)
package:
	@echo "Pacchetti previsti in M7 (vedi specs/07-roadmap.md)"

clean:
	rm -rf bin dist
