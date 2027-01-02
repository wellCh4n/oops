BINARY := oops
BUILD_DIR := build

.PHONY: help run build test test-race vet fmt lint routes skill-test web-dev web-test web-lint web-build clean

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  %-14s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

run: ## Run the Go backend locally (uses config/config.toml or legacy application.yml)
	go run ./cmd/oops

build: ## Build a static Go backend binary into build/oops
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o $(BUILD_DIR)/$(BINARY) ./cmd/oops

test: ## Run all Go unit tests
	go test ./...

test-race: ## Run all Go unit tests with race detector
	go test -race ./...

vet: ## Run go vet across all packages
	go vet ./...

fmt: ## Format all Go source files with gofmt
	gofmt -s -w cmd internal migrations assets

lint: ## Run golangci-lint (requires golangci-lint installed)
	golangci-lint run ./...

routes: ## Regenerate tests/integration/routes.json from router.go
	python3 tests/integration/scripts/extract_routes.py > tests/integration/routes.json

skill-test: ## Run Skill CLI launcher unit tests
	python3 -m unittest discover -s tests/skill -p 'test_*.py' -v

web-dev: ## Start Next.js frontend dev server
	cd web && pnpm dev

web-test: ## Run frontend unit tests
	cd web && pnpm test

web-lint: ## Run frontend ESLint checks
	cd web && pnpm lint

web-build: ## Build Next.js frontend for production
	cd web && pnpm build

clean: ## Remove local build artifacts
	rm -rf $(BUILD_DIR) $(BINARY)
