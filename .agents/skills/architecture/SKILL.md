---
name: architecture
description: Analyzes and evolves the project's architecture, service boundaries, dependencies, and infrastructure decisions. Use when a task affects multiple services, introduces infrastructure, changes boundaries, or may require an architectural decision.
---

# Architecture Skill

## Objective

Preserve a simple, evolvable automation-platform architecture while allowing
requirements to grow.

## Read first

1. `AGENTS.md`
2. `docs/engineering-principles.md`
3. `docs/architecture.md`
4. `docs/workflow.md`
5. `docs/api-conventions.md`
6. relevant contracts under `services/<service>/api/openapi.yaml`
7. `docs/decisions/README.md` and relevant ADRs

Do not scan the entire repository unless necessary.

## Rules

- Identify the smallest sound change and smallest boundary affected.
- Prefer extending an existing service or component.
- Justify any new abstraction, dependency, service, or infrastructure component.
- Treat a new service as an architectural decision, not a default solution.
- Keep Node-RED as the primary workflow orchestrator.
- Keep deterministic capabilities in stateless Go services.
- Keep `workflow-service` as the sole writer of durable run state.
- Keep the single Go module and service-local domain models; no shared domain
  models.
- Keep agentic reasoning bounded and replaceable.
- Avoid introducing infrastructure without a concrete requirement.
- Respect the Compose/VPS deployment decision: internal services stay on the
  internal network with no public ports.
- Preserve future compatibility with asynchronous execution without adding a
  broker prematurely.

## When an ADR is warranted

Recommend an ADR when the change:
- introduces a new infrastructure dependency
- changes service ownership
- changes the orchestration model
- changes persistence strategy materially
- changes API/ID/correlation/idempotency conventions
- introduces a new agent runtime/protocol
- creates a new long-lived architectural constraint

Do not create ADRs for ordinary implementation details.

Use `docs/decisions/template.md`, number sequentially, add the ADR to the index
in `docs/decisions/README.md`, and update affected docs after acceptance.

## Output

For architectural work, report:

1. current architecture relevant to the change
2. affected boundaries
3. options considered
4. recommended option
5. consequences
6. files/contracts/ADRs likely to change
7. whether an ADR is warranted and its proposed path
