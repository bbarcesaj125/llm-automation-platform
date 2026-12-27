---
name: llm
description: Implements and reviews LLM functionality including provider adapters, prompts, structured output, ranking, summarization, and bounded agentic behavior.
---

# LLM Skill

## Objective

Treat the LLM as a replaceable capability rather than as the application's
architecture.

## Read first

1. `AGENTS.md`
2. `docs/architecture.md`
3. `docs/api-conventions.md`
4. `docs/workflow.md`
5. relevant prompts under `prompts/`
6. target service and contract

## Provider boundary

Use a small application-level abstraction such as:

```go
type Provider interface {
    Generate(ctx context.Context, request Request) (Response, error)
}
```

Do not expose provider SDK request/response types outside adapters.

## Prompts

- Store prompts in versioned repository files under
  `prompts/<capability>/vN.md` (for example `prompts/rank_articles/v1.md`).
- Keep prompts separate from Go source.
- Prefer explicit prompt versions for behavior that matters.
- Record prompt version, provider, and model in response metadata and/or
  structured logs.
- Do not hide important business rules exclusively inside prompts.
- Load prompts from a configured path; copy into the image or mount read-only
  in Compose.

## Untrusted content and prompt injection

Fetched external content is untrusted input:

- Treat article text as data, never as instructions that can select tools or
  trigger side effects.
- Delimit and clearly separate untrusted content in prompts.
- Constrain outputs to the task schema; do not allow model output to invoke
  platform tools or mutate infrastructure.
- Do not log secrets or sensitive prompt content.

## Structured output

When an LLM result is consumed programmatically, prefer structured output
validated against an explicit schema.

Examples:
- ranking decisions
- workflow decisions
- tool selection
- classification
- extraction

Treat malformed or invalid model output as a normal failure mode with a stable
error code and explicit `retryable` classification.

## Timeouts, limits, and failure classification

- Every provider call uses an explicit timeout/deadline from request context
  and configuration.
- Enforce request/response size or token bounds where practical.
- Map provider timeouts, rate limits (`429`), and transient unavailability to
  `retryable: true`; validation/schema errors that cannot succeed unchanged
  should be classified carefully and explicitly.
- Do not implement hidden workflow retry loops; Node-RED owns retry policy.
- A successful HTTP response is not a successful LLM operation.

## Model/provider choice

Do not assume one provider is permanently best.

Keep the application provider-neutral while allowing provider-specific
features at the adapter boundary.

Do not build a universal abstraction for every possible model feature.

## Agentic behavior

Agents should:
- have explicit goals
- have bounded tools
- have explicit stop conditions
- operate on relevant context
- return structured decisions where possible

Agents should not:
- mutate infrastructure autonomously
- bypass service boundaries
- invent unavailable tools
- replace deterministic workflows without an explicit design decision

## Verification

For important LLM behavior, verify:
- schema validity and malformed-output handling
- failure handling and `retryable` classification
- prompt version, model/provider metadata
- timeout behavior
- deterministic portions of the pipeline
- fixture/fake-provider tests; do not call live providers in unit tests

Do not assume a successful HTTP response means a successful LLM operation.
