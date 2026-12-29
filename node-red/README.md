# Node-RED

Node-RED owns workflow orchestration: sequencing, branching, retries, scheduling,
and correlation.

## Files

- `flows.json` - tracked workflow definitions
- `settings.js` - minimal runtime settings using environment variables
- `package.json` - additional node dependencies when needed

## Newsletter workflow

Trigger manually with `Run Newsletter`, or on a schedule with
`Scheduled Newsletter` (default: Saturday 08:00 `Europe/Paris`; edit the inject
node's crontab in Node-RED to change it). The Node-RED container uses
`TZ=Europe/Paris`, and scheduled runs use a stable idempotency key per UTC
hour slot so retries do not create duplicate runs.

Required configuration:

- `SOURCES_JSON`: JSON array of fetch sources. Exemplar:
  ```json
  [{"type":"hn","days":7,"min_points":100,"limit":25},{"type":"lobsters","days":7,"limit":25},{"type":"rss","url":"https://feeds.arstechnica.com/arstechnica/index","limit":15},{"type":"rss","url":"https://simonwillison.net/atom/everything/","limit":10},{"type":"rss","url":"https://www.latent.space/feed","limit":10},{"type":"rss","url":"https://newsletter.pragmaticengineer.com/feed","limit":8},{"type":"rss","url":"https://blog.cloudflare.com/rss/","limit":10},{"type":"rss","url":"https://blog.trailofbits.com/feed/","limit":10}]
  ```
- `FEED_URLS`: legacy comma-separated RSS fallback used only when
  `SOURCES_JSON` is empty
- `NEWSLETTER_TO`: comma-separated newsletter recipient emails (required)
- `NEWSLETTER_TITLE`: optional newsletter title
- `MAX_CANDIDATE_ARTICLES`: candidate cap sent to ranking (default 45)
- `MAX_CANDIDATES_PER_SOURCE`: per-source candidate cap before ranking
  (default 8)
- `MAX_ARTICLES`: number of top-ranked articles summarized/emailed (default 10)
- `SERVICE_RETRY_ATTEMPTS`: total attempts per service call (default 3)
- `SERVICE_REQUEST_TIMEOUT_MS`: per-request HTTP timeout for service calls (default 90000)

Service URLs come from environment variables (`WORKFLOW_SERVICE_URL`,
`FETCH_SERVICE_URL`, `LLM_SERVICE_URL`, `NEWSLETTER_SERVICE_URL`).

## Rules

- Never store credentials or secrets in `flows.json`.
- `settings.js` disables telemetry/update notifications and Welcome tours so
  the editor opens without recurring prompts.
- Send `X-Run-ID` and `X-Step-ID` on workflow-related calls; `POST /v1/runs`
  uses `X-Step-ID` and `Idempotency-Key` without `X-Run-ID`.
- Persist durable state only through `workflow-service`.
- Before summarization, the top selected articles are sent through
  `fetch-service` enrichment for sparse page content and substantial HN comment
  discussions.
- Summarization produces per-article categories and an editorial intro; the
  top-ranked article is rendered as the featured card in the email.
- Email delivery is a required workflow step after persisting the rendered
  newsletter; failures route through the normal failure handler.
- Keep retry policy visible in the flow and respect the API `retryable` flag.
  The `Call Service with Retry` subflow retries retryable failures after a
  1 second delay up to `SERVICE_RETRY_ATTEMPTS`.
- Failure paths attempt to transition the run to `FAILED` and emit workflow
  failure details to the debug sidebar.

See `docs/workflow.md` and `docs/api-conventions.md`.
