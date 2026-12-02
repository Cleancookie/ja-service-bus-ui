SHELL := /bin/bash
.DEFAULT_GOAL := help

BIN_DIR   := build/bin
EXE       := $(BIN_DIR)/ja-service-bus-ui.exe
LOG       := $(BIN_DIR)/ja-service-bus-ui.log
FRONTEND  := frontend
DIST      := $(FRONTEND)/dist
NODE_MODS := $(FRONTEND)/node_modules

# Stamped into the binary so a built exe can be traced back to a commit.
VERSION   ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS   := -X main.version=$(VERSION)

# Sources that should trigger a rebuild.
GO_SRC    := $(shell find . -name '*.go' -not -path './frontend/*' 2>/dev/null)
WEB_SRC   := $(shell find $(FRONTEND)/src -type f 2>/dev/null) \
             $(FRONTEND)/index.html $(FRONTEND)/vite.config.ts \
             $(FRONTEND)/svelte.config.js $(FRONTEND)/package.json

.PHONY: help
help:
	@echo 'ja-service-bus-ui'
	@echo
	@echo '  make windows      cross-compile $(EXE)'
	@echo '  make open         build, then launch $(EXE) in the background'
	@echo '  make check        fmt + vet + typecheck + tests'
	@echo '  make release      tag the next version and push it; CI publishes it'
	@echo
	@echo '  make smoke        run the live Service Bus smoke test'
	@echo '  make web          run the Vite dev server on :5173'
	@echo
	@echo '  make clean        remove build output'

# --- build -------------------------------------------------------------------------

.PHONY: windows
windows: $(EXE)
	@echo "built $(EXE) ($(VERSION))"
	@ls -lh $(EXE) | awk '{print "  size: " $$5}'

# -s skips Wails' own frontend step, since $(DIST) is already a prerequisite.
# Cross-compiling to Windows works from Linux because the Windows webview
# binding needs no cgo.
$(EXE): $(GO_SRC) $(DIST) wails.json
	@mkdir -p $(BIN_DIR)
	wails build -platform windows/amd64 -s -ldflags "$(LDFLAGS)" -o ja-service-bus-ui.exe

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
	cd $(FRONTEND) && npm test
	go test ./...
	@echo "all checks passed"

# --- release -----------------------------------------------------------------------

# Tags the next version - worked out from the commit emoji, or V=vX.Y.Z to
# choose - then pushes main and the tag. The tag is what
# .github/workflows/release.yml builds and publishes; running apps update from it.
.PHONY: release
release: check
	@test -z "$$(git status --porcelain --untracked-files=no)" || { echo 'commit or stash first'; exit 1; }
	@test "$$(git branch --show-current)" = main || { echo 'release from main'; exit 1; }
	git fetch -q origin main
	@git merge-base --is-ancestor origin/main HEAD || { echo 'origin/main has commits main lacks: pull first'; exit 1; }
	$(eval V ?= $(shell scripts/next-version.sh))
	@[[ "$(V)" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$$ ]] || { echo 'V must look like v1.2.3'; exit 1; }
	git tag -a $(V) -m "ja-service-bus-ui $(V)"
	git push --atomic origin main $(V)
	@echo "released $(V): https://github.com/Cleancookie/ja-service-bus-ui/actions"

# --- housekeeping ------------------------------------------------------------------

.PHONY: clean
clean:
	rm -rf $(BIN_DIR) $(DIST)
