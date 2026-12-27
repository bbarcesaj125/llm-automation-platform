# Node-RED

Node-RED owns workflow orchestration: sequencing, branching, retries, scheduling,
and correlation.

## Files

- `flows.json` - tracked workflow definitions
- `settings.js` - minimal runtime settings using environment variables
- `package.json` - additional node dependencies when needed

## Rules

- Never store credentials or secrets in `flows.json`.
- Use service URLs from environment variables
  (`WORKFLOW_SERVICE_URL`, `FETCH_SERVICE_URL`, `LLM_SERVICE_URL`,
  `NEWSLETTER_SERVICE_URL`).
- Send `X-Run-ID` and `X-Step-ID` on workflow-related calls; `POST /v1/runs`
  uses `X-Step-ID` and `Idempotency-Key` without `X-Run-ID`.
- Persist durable state only through `workflow-service`.
- Keep retry policy visible in the flow and respect the API `retryable` flag.

See `docs/workflow.md` and `docs/api-conventions.md`.
