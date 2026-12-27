# ADR-0001: Repository layout and single Go module

- Status: Accepted
- Date: 2026-12-27

## Context

The platform contains multiple bounded Go services orchestrated by Node-RED.
The repository needs an idiomatic Go structure that supports multiple
deployable services, prevents accidental cross-service coupling, and keeps
builds and tooling simple.

## Decision

Use a single Go module at the repository root (`go.mod`, `go.sum`).

Repository layout:

- `services/<service>/cmd/<service>/main.go` - service entrypoint
- `services/<service>/internal/...` - service-local api, service, adapters,
  repository, domain, and config packages
- `services/<service>/api/openapi.yaml` - service API contract
- `internal/platform/...` - small cross-cutting non-domain packages (logging,
  HTTP server middleware/error mapping, HTTP client propagation, env config)
- `prompts/` - versioned prompt artifacts
- `node-red/` - Node-RED flows, settings, and dependencies
- `infra/` - Compose configuration, Node-RED Dockerfile, env example
- `docs/decisions/` - ADRs
- root `Makefile` for common build/test/validation commands

Rules:

- Keep domain models local to each service.
- Do not create `shared/models` or shared domain/DTO packages.
- Root `internal/platform` contains only cross-cutting infrastructure helpers.
- Each service keeps its own `internal/` directory so Go's internal-package
  rule prevents other services from importing its internals.
- Per-service Dockerfiles build with the repository root as context.
- Do not create per-service Go modules or `go.sum` files.

## Consequences

### Positive

- One version, one dependency graph, simpler CI and tooling.
- Service internals are protected from cross-service imports by Go's internal
  package rules.
- Clear per-service ownership while keeping a single buildable repository.

### Negative / Trade-offs

- Services share dependency versions in one module.
- Shared helper packages require discipline to avoid becoming a dumping ground.

## Alternatives considered

- Multiple Go modules per service — rejected for extra tooling and version
  coordination overhead without a current requirement.
- `shared/models` package — rejected because shared domain/DTO models violate
  service ownership and boundary rules.
