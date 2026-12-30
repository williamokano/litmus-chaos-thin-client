COMPOSE := docker compose -f dev/compose.yaml

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		sort | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

.PHONY: lint
lint: ## Run the linters
	golangci-lint run --build-tags integration

.PHONY: test
test: ## Run the unit tests
	go test -race -cover ./...

.PHONY: up
up: ## Start a local Litmus on http://localhost:1337 (admin / litmus)
	$(COMPOSE) up -d --wait

.PHONY: down
down: ## Stop the local Litmus and delete its data
	$(COMPOSE) down -v

.PHONY: test-integration
test-integration: up ## Run every test, including those that need Litmus
	go test -race -count=1 -tags integration ./...
