---
name: verification
description: Verifies implementation changes through targeted tests, contract checks, integration checks, and architectural review without modifying code during review.
---

# Verification Skill

## Objective

Determine whether an implementation is complete, correct, and consistent with
the project constitution.

## Verification sequence

1. Inspect the diff.
2. Check the task requirements.
3. Check affected API contracts and `docs/api-conventions.md`.
4. Check affected docs and ADRs.
5. Run targeted tests.
6. Run broader relevant tests.
7. Check formatting/static checks where applicable.
8. Review architecture impact.
9. Report remaining risks.

## Go

Use `make check` as the standard pre-completion gate when available. Otherwise
use appropriate project commands, normally including:

```text
go test ./...
go test -race ./...
go vet ./...
gofmt -l .   # report only; do not rewrite files during read-only review
```

Do not run commands that mutate source files during a read-only review. Check
the change against `docs/engineering-principles.md`, including that no
opportunistic refactors or speculative abstractions were added.

## Contract verification

Check that:
- OpenAPI 3.1 contract matches handlers
- generated code is current when generation is used
- correlation headers (`X-Run-ID`, `X-Step-ID`, create-run exception) and
  `Idempotency-Key` behavior are implemented
- error envelope shape (`code`, `message`, `retryable`) is consistent
- request/response behavior is tested
- breaking changes are intentional
- the repository's contract validation target passes when present

## Integration

When relevant, verify:
- PostgreSQL connectivity and migrations
- `docker compose -f infra/compose.yaml config` validity
- Docker Compose healthchecks
- service-to-service calls with correlation propagation
- Node-RED workflow behavior and flow tests when present
- no secrets committed and no internal services publicly exposed

Do not claim end-to-end verification if only unit tests were run.

## Architecture review

Look specifically for:
- accidental new dependencies
- service-boundary violations
- shared domain models or misuse of `internal/platform`
- duplicated domain ownership
- hidden orchestration inside services
- state writes bypassing `workflow-service`
- SSRF/unsafe URL handling or unsafe HTML rendering
- prompt injection or untrusted content not treated as data
- unnecessary infrastructure
- excessive abstractions
- unrelated changes

## Final report

Separate:
- verified
- not verified
- failures
- risks
- recommended follow-up
