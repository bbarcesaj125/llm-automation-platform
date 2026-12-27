---
name: develop
description: Executes the project's standard development loop: understand the task, gather targeted context, plan the smallest change, implement it, verify it, and review the result.
---

# Development Skill

Use this as the default development loop for non-trivial repository tasks.

## Phase 1 - Understand

Read:

1. `AGENTS.md`
2. `docs/engineering-principles.md`
3. the task
4. relevant documentation under `docs/` (including `docs/api-conventions.md`
   when APIs, headers, errors, or timeouts are involved)
5. relevant ADRs under `docs/decisions/`
6. relevant contracts
7. relevant source and tests

Do not read unrelated parts of the repository.

## Phase 2 - Classify

Classify the task as:

- small: localized implementation change
- medium: multiple files or one service boundary
- architectural: new infrastructure, service boundary, orchestration model,
  persistence strategy, API convention, or agent runtime

Small tasks may proceed directly to implementation.

Medium tasks should produce a short plan.

Architectural tasks require explicit analysis and an ADR when warranted.

## Phase 3 - Plan

State:
- affected files/components
- intended change
- tests to add/update
- documentation, contracts, and ADRs to update
- architecture impact
- assumptions

Prefer the smallest sound change per `docs/engineering-principles.md`. If the
smallest diff would create a boundary violation or lasting design debt, surface
the trade-off.

If an architectural decision is required, stop and surface it rather than
silently making it.

## Phase 4 - Implement

Follow the relevant skill(s):
- `api-contract` for OpenAPI/DTO changes
- `go-service` for Go service code
- `llm` for provider/prompt/structured-output work
- `node-red` for flows/orchestration
- `architecture` for boundary/decision work

Keep changes scoped to the task.

Do not opportunistically refactor unrelated code.

## Phase 5 - Verify

Run:
- targeted tests first
- relevant broader tests second
- formatting/static checks as appropriate
- contract validation when APIs changed
- `make check` as the pre-completion gate when available

Fix failures caused by the implementation.

Do not hide or weaken tests.

## Phase 6 - Update documentation and review

Update affected contracts, docs, and ADRs.

Review the final diff against:
- task requirements
- `AGENTS.md`
- relevant contracts and `docs/api-conventions.md`
- architecture and ADRs
- tests

For meaningful changes, use the `reviewer` subagent when available.

## Definition of done

- change is scoped and satisfies the task
- tests cover meaningful behavior and pass
- contracts are updated and validated when APIs changed
- affected docs/ADRs are updated
- no secrets or unrelated changes were introduced

## Completion report

Report:

### Changed
What was implemented.

### Verification
What was actually tested.

### Architecture
Whether any boundary or design decision changed.

### Risks
Known limitations or unverified areas.

### Follow-up
Only concrete next steps; do not invent a backlog.
