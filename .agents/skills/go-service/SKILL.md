---
name: go-service
description: Implements and reviews Go services in this automation platform using the project's HTTP, PostgreSQL, logging, testing, and dependency-boundary conventions.
---

# Go Service Skill

## Read first

1. `AGENTS.md`
2. `docs/engineering-principles.md`
3. `docs/architecture.md`
4. `docs/api-conventions.md`
5. relevant ADRs under `docs/decisions/`
6. the target service
7. its OpenAPI contract under `services/<service>/api/openapi.yaml`
8. relevant tests

## Conventions

- Target Go 1.27.x in the single root Go module.
- Prefer standard-library packages.
- Use `net/http` and modern `http.ServeMux`.
- Use `pgx` for PostgreSQL. Do not use SQLite for platform persistence.
- Prefer SQL over an ORM. Keep migrations in `services/<service>/migrations/`
  when the service owns persistence.
- Use `log/slog` for structured logging.
- Use `context.Context` for request-scoped cancellation and deadlines.
- Keep domain/application logic independent of HTTP transport.
- Keep provider or infrastructure SDK types at adapter boundaries.
- Prefer concrete types unless an interface is needed at a boundary or for
  testing. Keep interfaces small and define them where consumed.
- Keep code simple, explicit, and boring; prefer composition over generic
  frameworks.
- Avoid goroutines without clear ownership and lifecycle.
- Do not create layers merely to satisfy a template.
- Keep domain models local to each service.
- Put only small cross-cutting non-domain helpers in
  `internal/platform/` (logging, correlation/error middleware, HTTP client
  propagation, env config). Never add domain models or DTOs there.

## Service shape

```text
services/<service>/
  cmd/<service>/main.go
  internal/
    api/            handlers, routes, middleware
    service/        application logic
    adapters/       external integrations, templates, providers
    repository/     persistence adapters (only if needed)
    domain/         service-local domain models
    config/         environment configuration
  api/openapi.yaml
  migrations/       only if the service owns persistence
  templates/        only if the service owns templates
  Dockerfile
```

Split files/packages further only when complexity warrants it. Tests live next
to packages as `*_test.go`.

## Runtime and configuration

- Configure services through environment variables; document required
  variables in `infra/env.example`. Do not commit secrets.
- `main` loads config, constructs dependencies, starts `http.Server` with
  explicit timeouts, and handles graceful shutdown.
- Expose `/healthz` and `/readyz`. `readyz` checks required dependencies such
  as PostgreSQL in `workflow-service`.
- Enforce request/response size limits.
- Use the shared HTTP client helper in `internal/platform/httpclient` so
  correlation headers, timeouts, and context deadlines are applied consistently.
- Each service has a `Dockerfile` built with the repository root as context.

## HTTP

Handlers should:
- validate transport input and correlation headers
- call application logic
- map application errors to the standard error envelope with stable `code`
  and authoritative `retryable`
- avoid containing business logic

Correlation middleware extracts `X-Run-ID` and `X-Step-ID` into request context
and logs. Follow the `POST /v1/runs` exception in `docs/api-conventions.md`.

Use explicit timeouts on servers, clients, and external calls.

## Errors

Errors should retain useful context without exposing secrets or internal
implementation details through the API.

Prefer wrapped errors internally and the stable error envelope externally
(`code`, safe `message`, `retryable`).

## Testing

At minimum:
- unit tests for meaningful application logic
- `httptest` for HTTP behavior, including correlation headers and error
  envelope
- `go test -race` for relevant packages
- integration tests for database behavior when practical (PostgreSQL via
  Compose, not SQLite)

Run targeted tests first, then the relevant broader test suite. Use
`make check` when available.

## Review

Check:
- context cancellation
- error handling and `retryable` classification
- timeout behavior
- input validation and size limits
- SQL correctness and migrations
- idempotency
- correlation logging (`run_id`, `step_id`, `error_code`)
- graceful shutdown and health endpoints
- no shared domain models or unnecessary abstractions
- no premature approval/HITL code in V1
