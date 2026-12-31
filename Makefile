BIN := bin/kipitshare
VERSION ?= $(shell cat VERSION 2>/dev/null || echo dev)
export CGO_ENABLED := 0
# Only goes up: raise it when coverage does.
COVERAGE_FLOOR := 93.5
GOLANGCI_LINT_VERSION := v2.15.0
PLAYWRIGHT_VERSION = $(shell node -p "require('./web/node_modules/@playwright/test/package.json').version")
DEV_ENV := KIPITSHARE_ADDR=:8080 KIPITSHARE_DATA_DIR=./data KIPITSHARE_LOG_LEVEL=debug KIPITSHARE_APP_URL=http://localhost:5173

.PHONY: all build ui ui-stub dev-api dev-web demo test cover e2e e2e-demo lint download-size bench-memory docker clean

all: build

ui:
	cd web && pnpm install --frozen-lockfile && pnpm build

# go:embed needs web/dist to exist; stub it when the UI hasn't been built.
ui-stub:
	@for d in admin download; do test -f web/dist/$$d/index.html || (mkdir -p web/dist/$$d && \
		echo '<!doctype html><p>UI not built. Run <code>make ui</code> or use the Vite dev server.</p>' > web/dist/$$d/index.html); done

build: ui
	go build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o $(BIN) ./cmd/kipitshare

# Go API on :8080; run `make dev-web` alongside for the Vite dev servers on :5173 (admin, proxies /api) and :5174 (download page).
dev-api: ui-stub
	$(DEV_ENV) go run ./cmd/kipitshare

dev-web:
	cd web && (pnpm dev:download & pnpm dev)

# The website's demo's server, for the browser: web's `pnpm pages` puts it in web/pages/demo.
demo:
	mkdir -p web/src/demo/gen
	GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o web/src/demo/gen/server.wasm ./cmd/kipitshare
	gzip -9 -n -c web/src/demo/gen/server.wasm > web/src/demo/gen/server.bin
	rm web/src/demo/gen/server.wasm
	cp -f "$$(go env GOROOT)/lib/wasm/wasm_exec.js" web/src/demo/gen/

# The website as published, its demo opened in WebKit, Chromium and Firefox.
e2e-demo: build demo
	cd web && pnpm pages
	docker run --rm --network host --add-host localhost:::1 --ipc host -u $$(id -u):$$(id -g) -e HOME=/tmp -e CI -e E2E_PORT \
		-v $(CURDIR):$(CURDIR) -w $(CURDIR)/web mcr.microsoft.com/playwright:v$(PLAYWRIGHT_VERSION)-noble \
		node_modules/.bin/playwright test -c playwright.demo.config.ts $(ARGS)

test: ui-stub
	go test ./...
	cd web && pnpm test

# Every Go test with the race detector and coverage of internal/; fails under COVERAGE_FLOOR.
cover: ui-stub
	CGO_ENABLED=1 go test -race -coverpkg=./internal/... -coverprofile=cover.out ./...
	@go tool cover -func=cover.out | awk -v floor=$(COVERAGE_FLOOR) '/^total:/ { sub("%", "", $$3); print "coverage " $$3 "% (floor " floor "%)"; if ($$3 + 0 < floor) exit 1 }'

# UI tests in real browsers (WebKit at phone size, Chromium desktop), in Playwright's image: no browser to install.
e2e: build
	docker run --rm --network host --ipc host -u $$(id -u):$$(id -g) -e HOME=/tmp -e CI -e E2E_PORT \
		-v $(CURDIR):$(CURDIR) -w $(CURDIR)/web mcr.microsoft.com/playwright:v$(PLAYWRIGHT_VERSION)-noble \
		node_modules/.bin/playwright test $(ARGS)

# gofmt, vet, the layer rules and file length (.golangci.yml), oxlint, types.
lint: ui-stub
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run
	cd web && pnpm lint && pnpm exec tsc -b

# The download page is what strangers load: its HTML, JS and CSS stay under 100 KB gzipped (fonts load as needed).
download-size:
	@total=0; for f in $$(find web/dist/download -name '*.html' -o -name '*.js' -o -name '*.css'); do \
		total=$$((total + $$(gzip -9 -c $$f | wc -c))); done; \
	echo "download page $$((total / 1024)) KB gzipped (budget 100 KB)"; test $$total -le 102400

# The memory budgets of docs/design.md (Linux): idle on 1000 files, 10 GB downloads (plain, TLS) and a 10 GB upload.
# The upload writes 10 GB: on disk under .bench, not a tmpfs /tmp.
bench-memory: ui-stub
	mkdir -p .bench && TMPDIR=$(CURDIR)/.bench go test -tags memory -run TestMemoryBudgets -count=1 -v ./cmd/kipitshare; \
		status=$$?; rm -rf .bench; exit $$status

docker:
	docker build --build-arg VERSION=$(VERSION) -t kipitshare -t ghcr.io/kipit-labs/kipitshare:dev .

clean:
	rm -rf bin web/dist
