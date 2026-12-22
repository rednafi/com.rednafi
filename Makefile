SHELL := /usr/bin/env bash
.SHELLFLAGS := -euo pipefail -c
MAKEFLAGS += --silent

.PHONY: init check-hugo build prune-pagefind dev test test-seo test-snapshots \
	update-snapshots test-mutations snapshot-bin lint format upload-post-image img-upload

BREW_PACKAGES := go hugo node oxipng

PAGEFIND_VERSION ?= 1.6.0
PRETTIER_VERSION ?= 3.10.3
WRANGLER_VERSION ?= 4.176.2

# screenshots render only in this image (linux/amd64, as on CI); keep it on the
# Playwright version that go.sum pins for playwright-go
PLAYWRIGHT_IMAGE ?= mcr.microsoft.com/playwright:v1.64.1-noble
SNAPSHOT_BIN := .cache/snapshots

PAGEFIND := npx -y pagefind@$(PAGEFIND_VERSION)
PRETTIER := npx -y prettier@$(PRETTIER_VERSION)
WRANGLER := npx -y wrangler@$(WRANGLER_VERSION)
PAGEFIND_EXTRAS := \
	public/pagefind/pagefind-ui.css \
	public/pagefind/pagefind-ui.js \
	public/pagefind/pagefind-component-ui.css \
	public/pagefind/pagefind-component-ui.js \
	public/pagefind/pagefind-highlight.js \
	public/pagefind/pagefind-modular-ui.css \
	public/pagefind/pagefind-modular-ui.js \
	public/pagefind/wasm.unknown.pagefind

# stateless bootstrap: install/verify every dep, prove with an in-memory build
init:
	if command -v brew >/dev/null 2>&1; then \
		for pkg in $(BREW_PACKAGES); do \
			brew list "$$pkg" >/dev/null 2>&1 || brew install "$$pkg"; \
		done; \
	else \
		for tool in go hugo node npm oxipng; do \
			command -v "$$tool" >/dev/null 2>&1 || { echo "$$tool is required"; exit 1; }; \
		done; \
	fi
	go mod download
	go run github.com/mxschmitt/playwright-go/cmd/playwright install chromium
	$(PAGEFIND) --version
	$(PRETTIER) --version
	$(WRANGLER) --version
	oxipng --version
	$(MAKE) check-hugo
	hugo --renderToMemory --quiet
	echo "init: all dependencies ready"

# hugo only warns when it is older than hugo.yaml's module.hugoVersion.min
check-hugo:
	@want="$$(sed -n 's/^ *min: "\(.*\)"/\1/p' hugo.yaml)"; \
	have="$$(hugo version | sed -E 's/^hugo v([0-9.]+).*/\1/')"; \
	if [ "$$(printf '%s\n%s\n' "$$want" "$$have" | sort -V | head -n 1)" != "$$want" ]; then \
		echo "hugo $$have is older than $$want (hugo.yaml); run: brew upgrade hugo"; exit 1; \
	fi

build: check-hugo
	go run ./scripts/frontmatter
	hugo --gc --cleanDestinationDir
	$(PAGEFIND)
	$(MAKE) prune-pagefind

prune-pagefind:
	rm -f $(PAGEFIND_EXTRAS)

# a development build in .cache/dev, so the server never overwrites the
# production public/ that the tests read; Pagefind indexes it once up front
DEV_DIR := .cache/dev

dev:
	go run ./scripts/frontmatter
	hugo --destination $(DEV_DIR) --cleanDestinationDir --quiet
	$(PAGEFIND) --site $(DEV_DIR) --quiet
	hugo server --destination $(DEV_DIR) --disableFastRender --bind 0.0.0.0 --ignoreCache

test: build
	go test -count=1 ./...

# the SEO guard alone: the checks that keep every page indexable and findable
test-seo: build
	go test -count=1 ./tests -run '^TestSEO'

# screenshot snapshots, in the pinned container because text renders
# differently per OS; a cross-compiled test binary, so the image needs no Go
SNAPSHOTS ?= ^TestSnapshotScreens$$

test-snapshots: build snapshot-bin
	$(call run-snapshots,)

# a human runs this after approving a screenshot change
update-snapshots: build snapshot-bin
	$(call run-snapshots,-e UPDATE_GOLDEN=1)

# prove each test kills the mutants (deliberate breaks) it guards against
test-mutations:
	go build -o .cache/mutate ./scripts/mutate
	exec .cache/mutate

snapshot-bin:
	mkdir -p $(SNAPSHOT_BIN) .cache/ms-playwright-go
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -c -o $(SNAPSHOT_BIN)/site.test ./tests
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o $(SNAPSHOT_BIN)/playwright github.com/mxschmitt/playwright-go/cmd/playwright

define run-snapshots
	docker run --rm --platform linux/amd64 --init --ipc=host $(1) \
		-e SNAPSHOTS=1 -v "$(CURDIR)":/site -w /site/tests \
		-v "$(CURDIR)/.cache/ms-playwright-go":/root/.cache/ms-playwright-go \
		$(PLAYWRIGHT_IMAGE) sh -c '/site/$(SNAPSHOT_BIN)/playwright --version >/dev/null && \
		/site/$(SNAPSHOT_BIN)/site.test -test.count=1 -test.run "$(SNAPSHOTS)"'
endef

lint:
	go vet ./...
	go tool staticcheck ./...
	unformatted="$$(gofmt -l scripts tests)"; \
	if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	go run ./scripts/lintcodeblocks --check
	go run ./scripts/frontmatter --check
	go run ./scripts/media --check
	$(PRETTIER) --check .

format:
	gofmt -w scripts tests
	go run ./scripts/lintcodeblocks
	go run ./scripts/frontmatter
	$(PRETTIER) --write .

img-upload upload-post-image:
	@if [ -z "$(post)" ] || [ -z "$(file)" ] || [ -z "$(name)" ]; then \
		echo "Usage: make img-upload post=<content.md> file=<image> name=<kebab-name>"; \
		echo ""; \
		echo "Examples:"; \
		echo "  make img-upload post=content/go/request_coalescing.md file=/tmp/diagram.png name=singleflight-flow"; \
		exit 1; \
	fi
	go run ./scripts/media --post "$(post)" --file "$(file)" --name "$(name)" --wrangler "$(WRANGLER)"
