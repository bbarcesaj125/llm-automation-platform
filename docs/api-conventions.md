# API Conventions

## Scope

These conventions apply to V1 service APIs.

- V1 uses HTTP/JSON.
- Each service defines its contract in `services/<service>/api/openapi.yaml`.
- OpenAPI 3.1 is the contract source of truth.
- Endpoints are versioned under `/v1`.
- API DTOs are separate from service domain models.
- Transport concerns stay out of domain logic.

## Correlation

Workflow-related calls carry correlation in HTTP headers:

- `X-Run-ID`: UUIDv7 of the existing run.
- `X-Step-ID`: stable identifier for the logical workflow step invocation.

`X-Step-ID` is required on every workflow-related call, including run
creation. `X-Run-ID` is required on every workflow-related call except
`POST /v1/runs`, where the run does not exist yet; `workflow-service` generates
the UUIDv7 and returns it in the response.

`step_id` is defined by the Node-RED workflow:

- unique within a run for each logical step invocation
- stable across retries of the same invocation
- distinct for repeated invocations, such as one summarization call per
  article

Example: `summarize-article-1`.

Health endpoints (`/healthz`, `/readyz`) are exempt from correlation headers.

Missing or invalid required correlation headers return `400` with a stable
error code such as `missing_correlation_header` or
`invalid_correlation_header`, with `retryable: false`.

Correlation belongs in headers, not duplicated in JSON request/response bodies.
Where `run_id` identifies a resource, it may also appear as a path parameter
(for example `/v1/runs/{run_id}/state`), but the headers are still sent for
uniform logging and middleware.

Service middleware extracts correlation into request context and structured
logs. Outbound service calls use the shared HTTP client helper in
`internal/platform/httpclient` so headers are propagated consistently.

## Identifiers

- Run IDs are UUIDv7, formatted as lowercase canonical UUID strings.
- `workflow-service` generates the run ID on creation.
- Domain identifiers may be deterministic strings derived from stable inputs
  (for example, article IDs derived from canonical URLs) rather than UUIDs.
- Timestamps use RFC 3339 UTC, for example `2026-12-27T10:00:00Z`.

## JSON conventions

- Field names use `snake_case`.
- Requests and responses are JSON objects unless the contract says otherwise
  (for example, rendered HTML may be returned as a string field).
- Validate input explicitly and reject malformed or invalid requests.
- Enforce request and response size limits.
- Prefer explicit schemas over opaque free-form objects.

## Idempotency

- `POST /v1/runs` requires `X-Step-ID` and `Idempotency-Key`.
- `workflow-service` creates the run with a generated UUIDv7. Repeating the
  same request with the same key returns the existing run rather than creating
  a duplicate. Reusing a key with a conflicting payload returns `409` with
  `idempotency_conflict`.
- Node-RED chooses deterministic idempotency keys where practical, such as a
  workflow ID plus schedule slot or manual trigger ID.
- Other mutating operations must be safe to retry where practical. Run state
  updates replace complete top-level state keys atomically as described in
  `docs/workflow.md`.
- Stateless capability services should avoid persistent side effects, so
  retrying a failed call cannot corrupt platform state.

## Error envelope

Every service error response uses the same envelope shape:

```json
{
  "error": {
    "code": "llm_provider_timeout",
    "message": "LLM provider request timed out",
    "retryable": true
  }
}
```

Rules:

- `code` is a stable, machine-readable `snake_case` value.
- `message` is concise and safe to show in logs or operators; never include
  secrets, stack traces, or internal implementation details.
- `retryable` is set from the service's failure classification and is
  authoritative for Node-RED retry decisions. Do not infer retryability from
  HTTP status alone.
- An optional `details` object may carry field-level validation information.
- Validation errors are non-retryable unless they represent a transient
  condition.

Status guidance:

| Status | Typical use | Retryable |
| --- | --- | --- |
| `400` | Malformed JSON, validation failure, missing/invalid correlation header | `false` |
| `404` | Unknown run or resource | `false` |
| `409` | Idempotency conflict or invalid lifecycle transition | `false` |
| `408`, `429` | Timeout or rate limit | `true` |
| `502`, `503`, `504` | Provider or dependency failure | Usually `true` for transient failures |
| `500` | Unexpected internal failure | Per error classification |

## Retries and timeouts

- Node-RED owns workflow retries. Services do not implement hidden logical
  retries that compete with orchestration.
- A timed-out call is a failure; retry safety must come from idempotency and
  state update semantics.
- Explicit timeouts are required on both sides: Node-RED HTTP request nodes and
  Go HTTP servers/clients.
- Per-capability timeout values are configurable through environment variables
  and documented in the relevant contract or configuration reference.
- Context deadlines must be respected through adapters and external calls.
- Do not retry non-retryable errors.

## Logging

Use `log/slog` with structured fields. Workflow-related logs include:

- `service`
- `operation`
- `run_id`
- `step_id`
- `error_code` on failures

Include `idempotency_key` on run creation where useful. Never log secrets,
credentials, authorization headers, or full sensitive prompts.

## Health endpoints

Every Go service exposes:

- `GET /healthz`: liveness
- `GET /readyz`: readiness, including required dependencies such as PostgreSQL
  for `workflow-service`

Health endpoints do not require correlation headers and are used by Compose
healthchecks.

## Contracts and compatibility

- Update the OpenAPI contract before or together with the implementation.
- Additive changes are preferred; intentional breaking changes require a new
  path version or an explicit migration decision.
- Validate contracts with the repository's contract-validation target/tooling
  and ensure generated code is current when generation is used.
- Handler tests must cover correlation headers, error envelope shape, and
  idempotent behavior where applicable.
