# The desktop window needs GTK/WebKit headers (see README); everything else
# builds without cgo. `make` builds what this machine can.

BIN     := bin
GOFLAGS := CGO_ENABLED=0
STATICCHECK ?= go run honnef.co/go/tools/cmd/staticcheck@v0.8.2
BUILD_FLAGS ?=
VERSION ?= dev
SOURCE_DIR ?= $(CURDIR)
LDFLAGS := -s -w -X github.com/Andr0id88/hivemind/internal/version.Version=$(VERSION) -X 'github.com/Andr0id88/hivemind/internal/version.SourceDir=$(SOURCE_DIR)'
PREFIX  ?= $(HOME)/.local

.DEFAULT_GOAL := all

.PHONY: all check test test-race staticcheck test-browser profile-terminal frontend hive server desktop run install clean cli-docs readme

frontend/node_modules: frontend/package-lock.json
	cd frontend && npm ci --no-audit --no-fund
	touch $@

all: test hive server

# Reuse the CI targets with a fresh local profile. Run in sequence so the
# browser build cannot replace embedded assets during Go checks.
check:
	sh contrib/isolated.sh $(MAKE) -j1 test hive server staticcheck test-race test-browser

# Server-tagged so the packages that import Wails compile without GTK.
test: frontend/node_modules
	$(GOFLAGS) go test -tags server ./...
	$(GOFLAGS) go vet -tags server ./...
	cd frontend && npx svelte-check --tsconfig ./tsconfig.json
	cd frontend && node scripts/check-tokens.mjs && node scripts/contrast.mjs
	cd frontend && node --experimental-strip-types --no-warnings --test scripts/*.test.ts

# Keep race instrumentation and the optional linter out of the rebuild path.
test-race:
	CGO_ENABLED=1 go test -race -tags server ./...

staticcheck:
	$(GOFLAGS) $(STATICCHECK) -tags server ./...

test-browser: frontend
	cd frontend && node scripts/test-browser.mjs

profile-terminal: frontend
	sh contrib/isolated.sh sh -c 'cd frontend && node scripts/profile-terminal.mjs'

frontend: frontend/node_modules
	cd frontend && npm run build

hive:
	$(GOFLAGS) go build $(BUILD_FLAGS) -trimpath -ldflags "$(LDFLAGS)" -o "$(BIN)/hive" ./cmd/hive

# The loopback web version of the app: same services, same frontend.
server: frontend
	$(GOFLAGS) go build $(BUILD_FLAGS) -trimpath -tags server,production -ldflags "$(LDFLAGS)" -o "$(BIN)/hivemind-server" .

# Needs gtk4 and webkitgtk-6.0 development packages.
desktop: frontend
	go build $(BUILD_FLAGS) -trimpath -tags production -ldflags "$(LDFLAGS)" -o "$(BIN)/hivemind" .

run: server
	$(BIN)/hivemind-server --open

# User scope, no sudo. `hive update` later replaces whatever is installed here.
# The desktop app is built too when this machine has its GTK headers; a
# bin/hivemind left from an earlier build is never installed in its place.
install: hive server
	install -d $(PREFIX)/bin
	install -m 0755 $(BIN)/hive $(BIN)/hivemind-server $(PREFIX)/bin/
	@if pkg-config --exists gtk4 webkitgtk-6.0 2>/dev/null; then \
		$(MAKE) --no-print-directory desktop VERSION=$(VERSION) && install -m 0755 $(BIN)/hivemind $(PREFIX)/bin/; \
	elif [ -f $(PREFIX)/bin/hivemind ]; then \
		echo "note: $(PREFIX)/bin/hivemind is NOT updated (no gtk4/webkitgtk-6.0 headers); it is an older build"; \
	fi

clean:
	rm -rf $(BIN) frontend/dist/assets frontend/dist/index.html

# The CLI reference in docs/cli.md, from the command table (a test fails when it drifts).
cli-docs:
	$(GOFLAGS) go run ./cmd/hive help --markdown > .cli.md
	awk '/<!-- hive help --markdown: begin -->/{print; while ((getline l < ".cli.md") > 0) print l; skip=1; next} /<!-- hive help --markdown: end -->/{skip=0} !skip' docs/cli.md > .cli-page.md
	cat .cli-page.md > docs/cli.md && rm -f .cli-page.md .cli.md

# The old name of cli-docs.
readme: cli-docs
