GO ?= go
GOFMT ?= gofmt
PNPM ?= pnpm
MYSQL ?= mysql
CONFIG_DIR ?= configs
SERVICES := activity trade gateway
# Normal builds need no native libraries. The race detector needs a native C compiler.
export CGO_ENABLED ?= 0

.DEFAULT_GOAL := help
.PHONY: help all build build-go build-web install deps go-download dev preview clean init-db
.PHONY: test test-go test-web test-race race integration mobile check lint vet typecheck
.PHONY: format fmt format-check fmt-check tidy verify client-install client-build client-dev
.PHONY: $(addprefix run-,$(SERVICES)) $(SERVICES)

help:
	@printf '%s\n' 'make install                  Download Go modules and install locked web dependencies' \
	  'make build | build-go | build-web' 'make activity | trade | gateway   Run one service in the foreground' \
	  'make dev | preview            Start Vite development or preview server' \
	  'make check                    Check formatting, vet, test and build' \
	  'make test | test-race | integration | mobile' 'make lint | format-check | fmt | tidy | verify | clean' \
	  'make init-db RESET=be261028   Drop and recreate development tables'

deps: install
install: go-download client-install
go-download:
	$(GO) mod download

all: build
build: build-go build-web
build-go:
	$(GO) build -trimpath -o bin/ ./cmd/...
build-web:
	$(PNPM) build

$(SERVICES): %: run-%
$(addprefix run-,$(SERVICES)): run-%:
	$(GO) run ./cmd/$* -config "$(CONFIG_DIR)/$*.yaml"

dev client-dev:
	$(PNPM) dev
preview:
	$(PNPM) preview
client-install:
	$(PNPM) install --frozen-lockfile
client-build: build-web

test: test-go test-web
test-go:
	$(GO) test -count=1 ./...
test-web:
	$(PNPM) test
race: test-race
test-race:
	CGO_ENABLED=1 $(GO) test -race -count=1 ./...
mobile:
	$(PNPM) test:mobile
integration:
	$(PNPM) test:integration

check: format-check vet test build
lint: format-check vet typecheck
vet:
	$(GO) vet ./...
typecheck:
	$(PNPM) typecheck
fmt: format
format:
	$(GO) fmt ./...
	$(PNPM) format
fmt-check: format-check
format-check:
	@files=$$( $(GOFMT) -l cmd internal) || exit 1; test -z "$$files" || { echo "$$files"; exit 1; }
	$(PNPM) format:check
tidy:
	$(GO) mod tidy
verify:
	$(GO) mod verify
	$(GO) mod tidy -diff
	$(PNPM) install --frozen-lockfile
clean:
	rm -rf -- bin dist

init-db:
	@test "$(RESET)" = be261028 || { echo 'Destructive reset. Specify RESET=be261028 for a disposable database.'; exit 1; }
	$(MYSQL) < deployments/sql/be261028.sql
