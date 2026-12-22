.PHONY: help deps update-deps check-deps fmt check-local check build demo

help:
	@echo "Arcade: deps update-deps check-deps fmt check-local check build demo"
	@echo "  deps         install locked dependencies on the host"
	@echo "  update-deps  refresh npm and Go modules, retaining TypeScript 6"
	@echo "  fmt          format runner-managed Go and web sources"
	@echo "  check-local  host checks without Docker, registries or a database after deps"
	@echo "  check        isolated Docker checks, PostgreSQL and Chromium"
	@echo "  demo         synthetic in-memory catalog on 127.0.0.1:8080"

deps:
	node scripts/dependencies.mjs lock
	go mod download
	npm --prefix web ci --prefer-offline --no-audit --no-fund

update-deps:
	node scripts/dependencies.mjs update

check-deps:
	node scripts/dependencies.mjs check

fmt:
	gofmt -w cmd internal
	npm --prefix web run format

# Keep the worker path sequential and independent of developer services.
check-local: export GOMAXPROCS = 2
check-local: export GOPROXY = off
check-local: export TEST_DATABASE_URL =
check-local: export DATABASE_URL =
check-local:
	node scripts/dependencies.mjs local
	@files=$$(gofmt -l cmd internal) && { test -z "$$files" || { echo "$$files"; exit 1; }; }
	go vet ./cmd/... ./internal/...
	go test -p 1 -count=1 ./cmd/... ./internal/...
	npm --prefix web run lint
	npm --prefix web run check
	npm --prefix web test -- --maxWorkers=1
	go build -buildvcs=false -o /dev/null ./cmd/arcade
	@out=$$(mktemp -d) || exit 1; trap 'rm -rf "$$out"' EXIT; \
		npm --prefix web run build -- --outDir "$$out" --emptyOutDir

check:
	sh scripts/check-docker.sh

build:
	go build -buildvcs=false -o arcade ./cmd/arcade
	npm --prefix web run build

demo:
	go run -buildvcs=false ./cmd/arcade -demo -addr 127.0.0.1:8080
