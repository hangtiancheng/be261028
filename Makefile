GO ?= go
PNPM ?= pnpm
MYSQL ?= mysql
CONFIG_DIR ?= configs
SERVICES := activity trade gateway
# Normal builds need no native libraries. The race detector needs a native C compiler.
export CGO_ENABLED ?= 0

.DEFAULT_GOAL := help
.PHONY: mobile help all build build-go build-web install deps dev preview test test-go test-web test-race integration check lint vet typecheck format fmt format-check tidy verify clean init-db $(addprefix run-,$(SERVICES)) $(SERVICES) client-install client-build client-dev

help:
	@printf '%s\n' 'make install                  Download Go modules and install locked web dependencies' \
	  'make build | build-go | build-web' 'make activity | trade | gateway   Run one service in the foreground' \
	  'make dev | preview            Start Vite development or preview server' \
	  'make check                    Check formatting, vet, test and build' \
	  'make test | test-race | integration | mobile' 'make fmt | tidy | verify | clean' \
	  'make init-db RESET=be261028   Drop and recreate development tables'

install deps:
	$(GO) mod download
	$(PNPM) install --frozen-lockfile

all: build
build: build-go build-web
build-go:
	$(GO) build -trimpath -o bin/ ./cmd/...
build-web:
	$(PNPM) run build

$(SERVICES): %: run-%
$(addprefix run-,$(SERVICES)): run-%:
	$(GO) run ./cmd/$* -config "$(CONFIG_DIR)/$*.yaml"

dev client-dev:
	$(PNPM) run dev
preview:
	$(PNPM) run preview
client-install:
	$(PNPM) install --frozen-lockfile
client-build: build-web

test: test-go test-web
test-go:
	$(GO) test -count=1 ./...
test-web:
	$(PNPM) run test
test-race:
	CGO_ENABLED=1 $(GO) test -race -count=1 ./...
mobile:
	$(PNPM) run test:mobile
integration:
	$(PNPM) run test:integration

check: format-check vet test build
lint: format-check vet typecheck
vet:
	$(GO) vet ./...
typecheck:
	$(PNPM) run typecheck
format fmt:
	$(GO) fmt ./...
	$(PNPM) run format
format-check:
	@files=$$(gofmt -l cmd internal) || exit 1; test -z "$$files" || { echo "$$files"; exit 1; }
	$(PNPM) run format:check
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
