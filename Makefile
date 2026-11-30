SHELL := /bin/bash
.DEFAULT_GOAL := help

BIN_DIR   := build/bin
EXE       := $(BIN_DIR)/asb-pro.exe
LOG       := $(BIN_DIR)/asb-pro.log
FRONTEND  := frontend
DIST      := $(FRONTEND)/dist
NODE_MODS := $(FRONTEND)/node_modules

# Sources that should trigger a rebuild.
GO_SRC    := $(shell find . -name '*.go' -not -path './frontend/*' 2>/dev/null)
WEB_SRC   := $(shell find $(FRONTEND)/src -type f 2>/dev/null) \
             $(FRONTEND)/index.html $(FRONTEND)/vite.config.ts \
             $(FRONTEND)/svelte.config.js $(FRONTEND)/package.json

.PHONY: help
help:
	@echo 'asb-pro'
	@echo
	@echo '  make windows      cross-compile $(EXE)'
	@echo '  make open         build, then launch $(EXE) in the background'
	@echo '  make check        fmt + vet + typecheck + tests'
	@echo
	@echo '  make smoke        run the live Service Bus smoke test'
	@echo '  make web          run the Vite dev server on :5173'
	@echo
	@echo '  make clean        remove build output'

# --- build -------------------------------------------------------------------------

.PHONY: windows
windows: $(EXE)
	@echo "built $(EXE)"
	@ls -lh $(EXE) | awk '{print "  size: " $$5}'

# -s skips Wails' own frontend step, since $(DIST) is already a prerequisite.
# Cross-compiling to Windows works from Linux because the Windows webview
# binding needs no cgo.
$(EXE): $(GO_SRC) $(DIST) wails.json
	@mkdir -p $(BIN_DIR)
	wails build -platform windows/amd64 -s -o asb-pro.exe

# Launch detached so the terminal stays usable; stdout/stderr go to the log.
.PHONY: open
open: $(EXE)
	@nohup $(EXE) >$(LOG) 2>&1 & echo "launched $(EXE) (pid $$!), log: $(LOG)"

$(DIST): $(NODE_MODS) $(WEB_SRC)
	cd $(FRONTEND) && npm run build
	@touch $(DIST)

$(NODE_MODS): $(FRONTEND)/package-lock.json
	cd $(FRONTEND) && npm install
	@touch $(NODE_MODS)

# --- development -------------------------------------------------------------------

.PHONY: smoke
smoke:
	go run ./cmd/smoke

.PHONY: web
web: $(NODE_MODS)
	cd $(FRONTEND) && npm run dev

# --- quality -----------------------------------------------------------------------

.PHONY: check
check: $(NODE_MODS)
	gofmt -w $(GO_SRC)
	go vet ./...
	cd $(FRONTEND) && npm run check
	go test ./...
	@echo "all checks passed"

# --- housekeeping ------------------------------------------------------------------

.PHONY: clean
clean:
	rm -rf $(BIN_DIR) $(DIST)
