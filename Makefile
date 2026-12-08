# Makefile for Lunar

GO       ?= go
GOFLAGS  ?=
DIST_DIR := dist

ifeq ($(OS),Windows_NT)
	EXE_EXT := .exe
	PREFIX  ?= $(USERPROFILE)
else
	EXE_EXT :=
	PREFIX  ?= /usr/local
endif

BINDIR    ?= $(PREFIX)/bin

LUNAR_BIN     := $(DIST_DIR)/lunar$(EXE_EXT)
LUNAR_LSP_BIN := $(DIST_DIR)/lunar-lsp$(EXE_EXT)

.PHONY: all build build-lunar build-lunar-lsp wasm test-wasm install uninstall test test-lua fmt vet clean help

all: build

## build: build dist/lunar and dist/lunar-lsp
build: build-lunar build-lunar-lsp

build-lunar:
	$(GO) build $(GOFLAGS) -o $(LUNAR_BIN) ./cmd/lunar

build-lunar-lsp:
	$(GO) build $(GOFLAGS) -o $(LUNAR_LSP_BIN) ./cmd/lunar-lsp

## wasm: build dist/lunar.wasm (the compiler for browsers) and copy Go's wasm_exec.js beside it
# (lib/wasm since Go 1.24, misc/wasm before; looked up only when wasm runs)
WASM_EXEC = $(firstword $(wildcard $(shell $(GO) env GOROOT)/lib/wasm/wasm_exec.js $(shell $(GO) env GOROOT)/misc/wasm/wasm_exec.js))

wasm:
	GOOS=js GOARCH=wasm $(GO) build $(GOFLAGS) -trimpath -ldflags="-s -w" -o $(DIST_DIR)/lunar.wasm ./cmd/lunar-wasm
	@test -n "$(WASM_EXEC)" || { echo "wasm_exec.js not found under $$($(GO) env GOROOT)/lib/wasm or misc/wasm"; exit 1; }
	cp "$(WASM_EXEC)" $(DIST_DIR)/wasm_exec.js

## test-wasm: compile every example with dist/lunar.wasm and with dist/lunar, and require the same Lua
test-wasm: build-lunar wasm
	node cmd/lunar-wasm/smoke.mjs

## install: copy the binaries to $(BINDIR); the stdlib declarations are built in
install: build
	mkdir -p "$(BINDIR)"
	cp $(LUNAR_BIN) $(LUNAR_LSP_BIN) "$(BINDIR)/"

## uninstall: remove what install copied
uninstall:
	rm -f "$(BINDIR)/lunar$(EXE_EXT)" "$(BINDIR)/lunar-lsp$(EXE_EXT)"

## test: run every Go test (runtime tests skip when Lua is missing)
test:
	$(GO) test ./...

## test-lua: like test, but fail instead of skipping when Lua 5.3/5.4 are missing
test-lua:
	LUNAR_REQUIRE_LUA=1 $(GO) test ./...

fmt:
	gofmt -w $$(git ls-files '*.go')

vet:
	$(GO) vet ./...

clean:
	rm -rf $(DIST_DIR)

help:
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/^## /  make /'
