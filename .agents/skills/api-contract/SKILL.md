---
name: api-contract
description: Designs, updates, and reviews OpenAPI HTTP contracts and their generated API types for the automation platform.
---

# API Contract Skill

## Objective

Keep service boundaries explicit and stable.

## Read first

1. `AGENTS.md`
2. `docs/api-conventions.md`
3. `docs/architecture.md`
4. `services/<service>/api/openapi.yaml`
5. relevant tests and handlers when reviewing

## Rules

- OpenAPI 3.1 is the contract source of truth at
  `services/<service>/api/openapi.yaml`.
- Use `/v1` base paths and HTTP/JSON.
- Keep API DTOs separate from service domain models.
- Prefer explicit request and response schemas.
- Use `snake_case` JSON fields and RFC 3339 UTC timestamps.
- Run IDs are UUIDv7.
- Include `X-Run-ID` and `X-Step-ID` header parameters for workflow-related
  operations, with the `POST /v1/runs` exception from
  `docs/api-conventions.md`.
- Require `Idempotency-Key` for `POST /v1/runs` and design other mutating
  operations for safe retries where practical.
- Use the standard error envelope with stable `code`, safe `message`, and
  authoritative `retryable`.
- Preserve backwards compatibility unless a breaking change is intentional.
- Never invent an endpoint merely because it might be useful later.

## Workflow

1. Inspect the existing contract and `docs/api-conventions.md`.
2. Identify the smallest schema/endpoint change.
3. Update OpenAPI first.
4. Update generated types/server/client code if generation is used; verify
   tooling supports OpenAPI 3.1.
5. Update handlers, correlation middleware, and application mappings.
6. Update tests, including correlation, error envelope, and idempotency.
7. Validate the contract with the repository's contract validation command.

## Boundary principle

A shared OpenAPI schema does not imply a shared Go domain model.

Mapping between API DTOs and internal models is intentional and protects
service ownership. Do not move DTOs or models into shared packages.
