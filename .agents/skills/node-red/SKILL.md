---
name: node-red
description: Designs, modifies, and reviews Node-RED workflows for the automation platform, including orchestration, retries, state persistence, and run correlation.
---

# Node-RED Skill

## Read first

1. `AGENTS.md`
2. `docs/workflow.md`
3. `docs/api-conventions.md`
4. `docs/architecture.md`
5. existing flows/settings under `node-red/`

## Objective

Keep Node-RED as the deterministic workflow orchestrator.

## Responsibilities

Use Node-RED for:
- sequencing
- branching
- scheduling
- retries
- workflow-level decisions
- run correlation
- future pause/resume behavior

Use Go services for domain capabilities.

## Workflow conventions

A workflow should make its major business steps visually obvious.

Typical V1 sequence:

```text
Create Run
  -> Mark Running
  -> Fetch
  -> Persist Articles
  -> Rank
  -> Persist Ranking
  -> Summarize
  -> Persist Summaries
  -> Build Newsletter
  -> Persist HTML
  -> Complete Run
```

Flows live in `node-red/flows.json` with `settings.js` and `package.json`.
Never store credentials or API keys in flow files. Use environment variables or
Node-RED credentials configured outside the repository.

## Correlation and idempotency

- Send `X-Run-ID` and `X-Step-ID` on every workflow-related service call,
  preferably through a shared subflow or header-preparation pattern.
- `POST /v1/runs` is the exception: send `X-Step-ID` and `Idempotency-Key`, no
  `X-Run-ID`, and use the returned `run_id`.
- Choose deterministic idempotency keys where practical (for example,
  workflow ID plus schedule slot or manual trigger ID).
- Use a stable `step_id` across retries of the same logical step; use a
  distinct `step_id` for repeated invocations such as per-article
  summarization.

## Errors and retries

Make error paths explicit with catch/error nodes.

Node-RED should decide whether to retry a failed capability based on the error
envelope's `retryable` flag. Retry count, backoff, and timeouts must be visible
in the flow. Avoid hidden retry loops inside function nodes or services.

Set explicit timeouts on HTTP request nodes where supported.

## State

Persist durable state through `workflow-service`; it is the sole writer of run
state.

Do not make Node-RED's in-memory message object the system of record.

State updates replace complete top-level keys atomically. Retrying persist
steps must be safe.

## Maintainability

- Prefer small, understandable flows.
- Name important nodes by business operation.
- Avoid large JavaScript function nodes that recreate application services.
- Keep service logic in Go.
- Keep workflow logic visible in the flow.
- When changing a flow, inspect the existing project structure and conventions
  before creating new patterns.

## Verification

- Validate flow JSON/settings syntax and test flows where practical (for
  example with `node-red-node-test-helper` when present).
- Verify correlation headers, error branches, retry limits, and persist
  steps.
- Do not claim end-to-end verification when only Go unit tests were run.
