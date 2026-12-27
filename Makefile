SHELL := /bin/sh
COMPOSE ?= docker compose -f infra/compose.yaml
PROD_COMPOSE ?= docker compose -f infra/compose.yaml -f infra/compose.prod.yaml
GO ?= go

.PHONY: up down logs prod-up prod-down prod-logs test test-race check build fmt fmt-check vet validate-contracts compose-config

up:
	$(COMPOSE) up -d --build

down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f

prod-up:
	$(PROD_COMPOSE) up -d --build

prod-down:
	$(PROD_COMPOSE) down

prod-logs:
	$(PROD_COMPOSE) logs -f

test:
	$(GO) test ./...

test-race:
	$(GO) test -race ./...

check: fmt-check vet test-race validate-contracts compose-config

build:
	$(GO) build -o bin/ ./services/...

fmt:
	$(GO) fmt ./...

fmt-check:
	@files="$$(find . -name '*.go' -not -path './.git/*' -not -path './bin/*')"; \
	if [ -n "$$files" ] && [ -n "$$(gofmt -l $$files)" ]; then \
		echo "Go files need formatting:"; \
		gofmt -l $$files; \
		exit 1; \
	fi

vet:
	$(GO) vet ./...

validate-contracts:
	npx --yes @redocly/cli lint services/*/api/openapi.yaml

compose-config:
	$(COMPOSE) config --quiet
