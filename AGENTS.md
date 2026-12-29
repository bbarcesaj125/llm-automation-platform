# Project Engineering Constitution

## Mission

This repository is an extensible automation platform.

The newsletter is a reference workload used to exercise the platform. Do not
optimize the architecture around newsletters alone.

## Architecture

- Node-RED is the primary workflow orchestrator.
- Go services provide bounded capabilities.
- PostgreSQL provides durable application state.
- V1 service communication uses HTTP/JSON.
- Service boundaries must remain explicit.
- Prefer extending an existing service over creating a new microservice.
- Do not introduce infrastructure for theoretical scalability.

Node-RED owns workflow sequencing, branching, retries, scheduling, and future
human-in-the-loop pauses.

Go services own deterministic capabilities, domain logic, external integrations,
and service-owned persistence. Capability services are stateless; Node-RED
persists results through `workflow-service`, which is the sole writer of run
state.

The LLM is a bounded decision/capability component. It must not silently replace
the deterministic orchestration layer.

## Repository layout

```text
docs/                         architecture, workflow, API conventions, ADRs
internal/platform/            cross-cutting non-domain helpers only
services/<service>/
  cmd/<service>/main.go       entrypoint
  internal/                   service-local api, service, adapters, domain, config
  api/openapi.yaml            service OpenAPI contract
  Dockerfile
prompts/                      versioned prompt artifacts
node-red/                     flows, settings, package metadata
infra/                        Compose config, Node-RED Dockerfile, env example
```

- Use one Go module at the repository root.
- Keep domain models local to each service. Never create shared domain or DTO
  packages such as `shared/models`.
- Root `internal/platform/` holds only small cross-cutting helpers (logging,
  HTTP middleware/client helpers, env config) with no domain logic.
- Service `internal/` packages are protected from other services by Go's
  internal-package rules.
- Architectural decisions are recorded in `docs/decisions/`.

## Documentation map

- `docs/architecture.md` - service boundaries, ownership, runtime, non-goals
- `docs/workflow.md` - run model, lifecycle, state updates, retries/idempotency
- `docs/api-conventions.md` - HTTP, IDs, correlation headers, errors, timeouts
- `docs/engineering-principles.md` - smallest sound change, idiomatic Go, dev workflow
- `docs/code-guide.md` - codebase mental model, conventions, manual change recipes
- `docs/reference-workload.md` - newsletter reference flow and acceptance criteria
- `docs/decisions/` - accepted ADRs and template

## Go

- Target Go 1.27.x.
- Single module at repository root.
- Prefer the standard library.
- Use net/http and modern ServeMux.
- Use pgx for PostgreSQL.
- Prefer SQL over an ORM.
- Keep domain models local to their service.
- Define API contracts independently with OpenAPI 3.1.
- Follow `docs/engineering-principles.md`: idiomatic Go, smallest sound change,
  avoid abstractions that do not solve a current problem.

## APIs

- HTTP/JSON for V1 under `/v1` paths.
- OpenAPI 3.1 is the API contract source of truth, at
  `services/<service>/api/openapi.yaml`.
- API DTOs must not become shared domain models.
- Carry `X-Run-ID` and `X-Step-ID` headers for workflow-related operations
  (see `docs/api-conventions.md` for the run-creation exception).
- Prefer idempotent operations; use `Idempotency-Key` on run creation.
- Keep transport concerns out of domain logic.
- Use the standard error envelope with stable `code` and `retryable`.

## Persistence

- PostgreSQL stores durable run state via `workflow-service`, the sole writer.
- PostgreSQL JSONB is acceptable for evolving workflow state.
- State updates replace complete top-level keys atomically.
- Normalize data when queryability, performance, retention, or ownership
  requirements justify it.
- Do not introduce CQRS or event sourcing without a concrete requirement.

## LLM

- Hide providers behind a small application-level interface.
- Do not leak provider SDK types through application/domain code.
- Prefer structured output for machine-consumed decisions.
- Keep prompts as versioned repository artifacts under `prompts/`.
- Treat fetched external content as untrusted input.
- Do not add a large LLM framework unless a concrete requirement justifies it.

## Reliability

- Use explicit timeouts.
- Treat failures as normal.
- Prefer orchestration-level retries.
- Classify failures with stable error codes and `retryable`.
- Avoid distributed transactions.
- Design external operations for safe retry where practical.

## Observability

- Use structured logging with log/slog.
- Include service, operation, run_id, and step_id where relevant.
- Log stable `error_code` on failures.
- Add distributed tracing only when there is a demonstrated need.

## Security

- Services are internal by default; internal services publish no public ports
  in Compose.
- Expose only what is necessary.
- Never commit secrets.
- Guard `fetch-service` against SSRF and unsafe URL targets.
- Sanitize/escape untrusted content in rendered HTML.
- Do not weaken security controls just to simplify development.

## Agentic AI

Agents consume platform capabilities; they do not own the platform.

Agents may inspect state, reason about goals, choose bounded tools, request
information, and produce structured decisions.

Agents must not silently:
- redesign the architecture
- add infrastructure
- bypass service boundaries
- modify unrelated parts of the repository
- replace deterministic workflow logic with opaque LLM behavior

Architectural changes require an explicit decision recorded as an ADR in
`docs/decisions/`.

## Change discipline

For non-trivial changes:

1. Understand the existing implementation and relevant documentation.
2. Identify affected boundaries and dependencies.
3. Propose the smallest sound change per `docs/engineering-principles.md`.
4. Implement it.
5. Verify it.
6. Update affected docs, contracts, and ADRs.
7. Review the result against this constitution.
8. Report assumptions, risks, and remaining work.

Prefer evolutionary changes over rewrites.

## Context discipline

Do not read the entire repository by default.

Start with AGENTS.md and the relevant documentation, then inspect only the
files and contracts needed for the task. Expand context when evidence requires it.

The repository is the source of truth. Do not invent APIs, files, behavior,
or architectural decisions that are not supported by the repository.
