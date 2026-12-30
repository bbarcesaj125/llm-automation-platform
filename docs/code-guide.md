# Code Guide

## Purpose

This document is a map of the codebase for manual development. It explains:

- how the system is put together and where responsibilities live
- how a newsletter run moves through the system
- the layering and conventions each Go service follows
- where to change things and what else must be updated with them
- common mistakes and gotchas

Read this together with:

1. `AGENTS.md` - engineering constitution and boundaries
2. `docs/architecture.md` - service ownership and system shape
3. `docs/workflow.md` - run lifecycle, state, retries, idempotency
4. `docs/api-conventions.md` - HTTP headers, error envelope, IDs
5. `docs/engineering-principles.md` - smallest sound change, idiomatic Go

---

## 1. System mental model

```text
Internet
  -> Caddy (:80/:443, automatic HTTPS)
       -> /oauth2/* ----------> oauth2-proxy -> Google SSO
       -> /v1/newsletter/latest -> workflow-service (SSO protected)
       -> everything else -----> Node-RED (SSO protected)

Node-RED (orchestrator)
  -> workflow-service (durable run state, PostgreSQL)
  -> fetch-service (RSS/Atom, HN, Lobsters, enrichment)
  -> llm-service (OpenRouter ranking/summarization, prompts)
  -> newsletter-service (HTML rendering, SMTP delivery)
```

Core rules:

- **Node-RED owns sequencing, branching, retries, scheduling, and step IDs.**
- **Go services are stateless capability providers**, except `workflow-service`,
  which is the sole writer of durable run state.
- **Capability calls are explicit workflow steps**; Node-RED persists results
  through `workflow-service`.
- **LLM output is always machine-validated** before it becomes state or HTML.
- **Secrets stay in environment variables** (`infra/.env`), never in code,
  flows, prompts, or logs.

---

## 2. Repository map

```text
AGENTS.md                  project constitution and repo rules
docs/                      architecture, workflow, API, deployment, decisions
docs/code-guide.md         this document

go.mod / go.sum            single Go module for the whole repository
Makefile                   dev, test, validation, and Compose commands

internal/platform/         cross-cutting, non-domain Go helpers only
  config/                  env helpers: String, Required, Duration
  logging/                 slog JSON logger with service field
  httpserver/              health routes, middleware, correlation, errors, server
  httpclient/              timeout client + correlation propagation

services/
  workflow-service/        run lifecycle + PostgreSQL state
  fetch-service/           content acquisition, parsing, enrichment
  llm-service/             OpenRouter + prompt loading + validation
  newsletter-service/      HTML rendering + SMTP delivery

prompts/
  rank_articles/vN.md      versioned ranking prompts
  summarize_articles/vN.md versioned summary prompts

node-red/
  flows.json               full reference workflow (checked in)
  settings.js              runtime settings (telemetry/tours disabled)
  package.json             Node-RED dependencies (currently none)
  Dockerfile in infra/docker/Dockerfile.node-red

infra/
  compose.yaml             local + shared service definitions
  compose.prod.yaml        production Caddy + oauth2-proxy overlay
  caddy/Caddyfile          reverse proxy + forward_auth routes
  env.example              documented env vars (no secrets)
  systemd/                 PostgreSQL backup service/timer
  Dockerfile.node-red      Node-RED image

scripts/
  deploy-vps.sh            guided VPS setup/deploy
  backup-postgres.sh       pg_dump + retention

services/<service>/
  cmd/<service>/main.go    entrypoint wiring
  internal/api/            HTTP handlers + DTOs + routes
  internal/service/        application logic + validation + interfaces
  internal/adapters/       network/LLM/template/SMTP adapters
  internal/domain/         service-local domain models/rules
  internal/config/         environment config for that service
  api/openapi.yaml         service contract (source of truth)
  migrations/              only workflow-service (embedded SQL)
  templates/               only newsletter-service (embedded HTML)
```

### Package boundary rules

- A service's `internal/` packages can only be imported by that service.
  Never import another service's `internal/` package.
- `internal/platform/` is shared by all Go services but must stay
  **non-domain**: logging, HTTP middleware/error writing, client helpers,
  env parsing. Never put `Article`, `Run`, DTOs, or business rules there.
- There are no shared domain/DTO packages. Each service defines its own models
  and maps at its API boundary.
- There is one Go module at the repository root. Do not add per-service
  `go.mod` files.

---

## 3. How a newsletter run travels through the code

### Node-RED flow order

Manual or scheduled trigger (`Scheduled Newsletter` defaults to Saturday 08:00
Europe/Paris; Node-RED container uses `TZ=Europe/Paris`):

1. `Init Run`
   - parses `SOURCES_JSON` (or legacy `FEED_URLS`)
   - creates a deterministic idempotency key for scheduled runs
2. `Create Run` (subflow) -> `POST workflow-service /v1/runs`
3. `Store Run ID and Mark Running` -> `PATCH /v1/runs/{id}/status`
4. `Prepare Fetch` -> `POST fetch-service /v1/fetch`
5. `Prepare Persist Articles` -> `PATCH /v1/runs/{id}/state` (`articles`)
6. `Prepare Rank`
   - deterministic candidate selection:
     - groups by `source`
     - scores by engagement + freshness
     - weighted round-robin using `source_priority / (already_selected + 1)`
       with per-source and total caps
     - `MAX_CANDIDATE_ARTICLES=45`, `MAX_CANDIDATES_PER_SOURCE=8`
   - `POST llm-service /v1/rank-articles` (prompt v3)
7. `Prepare Persist Ranking` -> state `ranked_articles` (includes category)
8. `Prepare Cluster Stories`
   - takes top `MAX_CLUSTER_CANDIDATES` (default 25) ranked articles
   - `POST llm-service /v1/cluster-stories` (prompt v1)
   - persists state `story_clusters`
9. `Prepare Enrich`
   - builds clusters, orders by highest member score, selects up to
     `MAX_ARTICLES` (default 10) primary story cards
   - drops duplicate articles; keeps up to `MAX_RELATED_PER_STORY` supporting
     links, with related blocks on at most `MAX_GROUPED_STORIES` cards
   - caps primary `security` stories at `MAX_SECURITY_ARTICLES` (default 1)
   - enriches only selected primary articles via
     `POST fetch-service /v1/enrich-articles`
10. `Prepare Summarize`
    - merges enriched page content / discussion excerpts into selected primary
      articles
    - `POST llm-service /v1/summarize-articles` (prompt v10)
11. `Prepare Persist Summaries`
    - stores state `summaries`, `editorial_intro`, `email_subject`, `preheader`
12. `Prepare Build Newsletter`
    - maps primary articles, summaries, and supporting links into sections
    - `POST newsletter-service /v1/build-newsletter`
13. `Prepare Persist Newsletter` -> state `newsletter.html`
14. `Prepare Send Newsletter` -> `POST newsletter-service /v1/send-newsletter`
15. `Prepare Complete Run` -> `PATCH status COMPLETED`
16. `Workflow Complete` debug node

Failure path:

- Any service error classification flows to `Prepare Failure`.
- It logs failure details and tries to `PATCH status FAILED`
  (`Mark Run Failed`), unless the run failed before creation.

### Shared retry subflow

`Call Service with Retry` contains:

```text
Capture Request -> HTTP Request -> Evaluate Response
                                      | success -> output 1
                                      | retryable failure -> Delay -> HTTP Request
                                      | final failure -> output 2
```

- `SERVICE_RETRY_ATTEMPTS` controls total attempts (default 3).
- `SERVICE_REQUEST_TIMEOUT_MS` sets Node-RED request timeout (default 90000).
- Retries use the `retryable` flag from the service error envelope.
- `Capture Request` preserves URL/method/headers/payload across retries.
- Ambiguous email failures are marked non-retryable to reduce duplicate sends.

### Durable state keys

`workflow-service` stores JSONB `state`; expected keys in the reference workload:

```json
{
  "articles": [],
  "ranked_articles": [],
  "story_clusters": [],
  "summaries": [],
  "editorial_intro": "",
  "email_subject": "",
  "preheader": "",
  "newsletter": { "html": "" }
}
```

State PATCH replaces complete top-level keys atomically. It does not merge
arrays or nested objects. Terminal runs (`COMPLETED`/`FAILED`) reject updates.

---

## 4. Go service layering conventions

Every service follows this flow:

```text
main.go
  -> config.Load()
  -> logging.New()
  -> construct adapters (one-time dependencies)
  -> construct service.New(adapters...)
  -> api.NewHandler(service, logger)
  -> httpserver.NewHandlerWithRoutes(...)
  -> httpserver.Run / RunWithOptions
```

Request flow:

```text
HTTP request
  -> httpserver middleware (correlation context, request logging)
  -> api handler
       - decode JSON with body limit
       - validate required correlation headers
       - map wire DTO -> domain/input
       - call service
       - map service/domain errors to error envelope
  -> service
       - validate/normalize input
       - apply business rules
       - call consumer-defined adapter interfaces
       - return domain result or typed error
  -> adapter
       - perform I/O (HTTP, DB, SMTP, template, provider)
       - map external errors to stable service errors with retryable flag
```

Layer rules:

- **API layer**: transport only. DTOs live in `internal/api`; never reuse
  OpenAPI DTOs as domain models. Handlers do not contain business rules.
- **Service layer**: application rules and validation. Define interfaces here
  where the service consumes them (`Store`, `Fetcher`, `Provider`,
  `PromptLoader`, `Renderer`, `Sender`). This makes fake doubles easy in tests.
- **Domain layer**: local types and pure rules. Never import `net/http`, `pgx`,
  OpenRouter SDK types, or other services' packages.
- **Adapters**: external world only. External SDK/provider/protocol types stay
  inside the adapter package.
- **Repository layer**: only `workflow-service` has one (`internal/repository`).
- **Config**: each service reads env in `internal/config`. Runtime code should
  not call `os.Getenv` directly.

### Error style

- Non-workflow services define `service.Error{Code, Message, Retryable}` and
  return `service.NewError(...)`.
- `workflow-service` uses domain sentinel errors (`domain.ErrNotFound`,
  `domain.ErrInvalidTransition`, ...) and maps them in the API handler.
- API handlers always write `httpserver.WriteError` with a stable `code`,
  safe `message`, and authoritative `retryable` boolean.
- Never expose stack traces, SQL errors, SMTP server internals, or secrets in
  responses.
- Validation errors are `invalid_request` and non-retryable unless genuinely
  transient.

### Correlation, IDs, and logging

- Workflow-related calls require `X-Run-ID` and `X-Step-ID` headers, except
  `POST /v1/runs` which requires `X-Step-ID` + `Idempotency-Key`.
- `httpserver.CorrelationMiddleware` parses headers into request context.
- Logs use `log/slog` with `service`, `operation`, `run_id`, `step_id`, and
  `error_code` where relevant.
- Run IDs are UUIDv7; article IDs are SHA-256 of normalized canonical URLs.
- Never log API keys, SMTP passwords, or full secrets.

---

## 5. Service-by-service cheat sheet

### `workflow-service` (`:8080`)

Role: durable run state and lifecycle. It is not the workflow engine.

Key files:

- `internal/domain/run.go`: `Run`, `Status`, transitions, state patch merge
- `internal/service/service.go`: store interface + application methods
- `internal/repository/postgres.go`: pgx queries, idempotency transaction,
  row-locked state/status updates
- `internal/repository/migrate.go`: embedded migration runner
- `migrations/001_init.sql`: `runs`, `run_idempotency_keys`
- `internal/api/handlers.go`: endpoints, headers, error mapping
- `api/openapi.yaml`: contract

Endpoints:

- `POST /v1/runs` - idempotent creation (`Idempotency-Key`)
- `GET /v1/runs/{run_id}`
- `PATCH /v1/runs/{run_id}/state` - replace supplied top-level keys
- `PATCH /v1/runs/{run_id}/status` - lifecycle transitions
- `GET /v1/newsletter/latest` - rendered HTML from latest completed run
  (browser/SSO endpoint, no correlation headers required; returns `text/html`)

Lifecycle: `PENDING -> RUNNING -> COMPLETED|FAILED`; `PENDING -> FAILED` also
allowed; terminal states have no outgoing transitions. State updates on
terminal runs are rejected with `invalid_lifecycle_transition`.

Conventions:

- Creating a run uses a transaction: insert run, insert idempotency key with
  `ON CONFLICT DO NOTHING`; conflict returns existing run or
  `idempotency_conflict` if `workflow_id` differs.
- State/status mutations use `SELECT ... FOR UPDATE` inside transactions.
- Request body limit is `MAX_REQUEST_BODY_BYTES` (default 10 MiB).
- `DATABASE_URL` is required; migrations run at startup automatically.
- Migration runner executes statements split by `;`. Keep migrations to simple
  statements separated by semicolons (avoid procedural blocks with embedded
  semicolons unless you update the runner).

### `fetch-service` (`:8081`)

Role: acquisition, normalization, enrichment. No database.

Key files:

- `internal/domain/article.go`: `Source`, `Article` (metadata, content,
  discussion excerpt, points/comments/tags)
- `internal/service/service.go`: source validation, per-source limits,
  cross-source dedupe/metadata merge, enrichment scheduling
- `internal/adapters/fetcher.go`: SSRF-safe HTTP client, RSS fetch, HN Algolia,
  Lobsters JSON
- `internal/adapters/rss.go`: RSS/Atom parsing, URL canonicalization,
  article ID, time parsing, HTML text cleanup
- `internal/adapters/enrich.go`: `go-readability` extraction + heuristic
  fallback, HTML cleanup, HN comment tree extraction
- `internal/api/handlers.go`: `/v1/fetch`, `/v1/enrich-articles`
- `api/openapi.yaml`

Source types (`SOURCES_JSON`):

- `rss`: `url` required; optional `limit` (default 20), `days` (7)
- `hn`: Algolia search; optional `days` (7), `min_points` (100), `limit` (25)
- `lobsters`: hottest + newest JSON; optional `days` (7), `limit` (25)
- All source types accept `priority` (1-5, default 1); it becomes
  `source_priority` and weights candidate selection.
- `rss` filters out items with a publication date older than `days` while
  preserving undated items and feed order.

Enrichment behavior (`POST /v1/enrich-articles`, max 20 articles):

- Runs at most 4 articles concurrently; per-article failures are best-effort
  and never fail the request.
- Fetches page content only when content is sparse (`< 500` chars, empty, or
  literally `Comments`) and keeps it only if extracted text is >=200 runes and
  longer than existing content. Uses `go-readability` first, then `x/net/html`
  heuristic fallback. Stored content capped at 6000 runes.
- Fetches HN discussion excerpts only when `discussion_url` is
  `https://news.ycombinator.com/item?id=...`, `comments >= 10`, and Algolia item
  API returns comments. Comments are collected breadth-first so top-level
  viewpoints are represented; cap ~15 comments / 4000 runes.
- Fetches Lobsters discussion excerpts when `discussion_url` points to
  `https://lobste.rs/s/<id>/...`, `comments >= 10`, and the story JSON returns
  comments; deleted/moderated comments are skipped, cap ~15 comments / 4000
  runes.
- All HTTP uses SSRF validation (http/https only, blocks loopback/private/
  link-local/CGNAT/multicast/userinfo), redirect checks, timeout, size cap.

Canonicalization/dedupe:

- Tracking params (`utm_*`, `fbclid`, `gclid`, `mc_cid`, `mc_eid`, `igshid`,
  `ref_src`) are removed; fragments and trailing slashes removed; query sorted.
- Article ID hashes a comparison key that normalizes `http` to `https` and
  strips a leading `www.`, while keeping the stored URL's scheme.
- Duplicate articles are merged: prefer https URL, keep longer content, max
  points/comments, max source priority, union tags, preserve a discussion URL.

### `llm-service` (`:8082`)

Role: provider-neutral LLM capability with prompts and strict validation.

Key files:

- `internal/service/service.go`: `Provider`/`PromptLoader` interfaces,
  prompt building, validation, aliases, category/intro rules
- `internal/adapters/openrouter.go`: OpenRouter chat completions adapter,
  response-size limits, error classification (`429`/timeout/auth/provider)
- `internal/adapters/prompt_loader.go`: reads
  `prompts/<capability>/vN.md`, rejects paths/versions
- `internal/api/handlers.go`: `/v1/rank-articles`,
  `/v1/summarize-articles`, `/v1/cluster-stories`
- `api/openapi.yaml`

Prompt defaults:

- Ranking: `v3`
- Summarization: `v10`
- Story clustering: `v1`

LLM call design:

- Inputs use short aliases `a1`, `a2`, ... so models don't have to copy 64-char
  article IDs; responses are mapped back to real article IDs and validated.
- Ranking: all input articles must appear exactly once; score 0-100; reason
  1-200 chars; `category` is required in v3+ from the allowed enum. Content
  truncated to 700 chars, with points/comments/tags passed as signals.
- Story clustering: validates a complete partition of input articles, exactly
  one `primary` per cluster, `supporting` with 1-120 char `distinct_value`,
  `duplicate` roles, topic 1-80 chars, max 40 articles. Content truncated to
  900 chars. Prompt v1.
- Summarization: summary 1-300 chars; `discussion_summary` is optional
  (≤300 chars when present) and may be empty when discussion lacks substantive
  arguments; `category` is required in v4+ from the allowed enum; v4+ require
  non-empty `editorial_intro` (1-600 chars); v6+ require `email_subject`
  (1-50 chars) and `preheader` (1-120 chars). Content truncated to 1800 chars,
  discussion excerpt 1500 chars.
- Meta-commentary guard: responses mentioning phrases like `provided metadata`,
  `page itself contains`, `site boilerplate`, `no further details`, `could not
  extract` are rejected with retryable `llm_invalid_output` so Node-RED retries.
  Generic discussion phrases such as `commenters discussed` or
  `mixed opinions` are rejected similarly.
- Provider returns `provider`/`model` metadata; handlers include metadata
  (`prompt_version`, `provider`, `model`) in responses. Never log API keys or
  full prompts.

### `newsletter-service` (`:8083`)

Role: deterministic HTML rendering + SMTP email delivery.

Key files:

- `internal/domain/newsletter.go`: `Newsletter`, `Section` (including
  category style fields, date, discussion metadata, and optional grouped
  `RelatedArticle` links)
- `internal/service/service.go`: validation/normalization, category style map,
  recipient/header validation, `Renderer`/`Sender` interfaces
- `internal/adapters/renderer.go`: embedded template execution with
  `newsletterTemplateData` (`Title`, `Intro`, `Sections`, `PreviewURL`)
- `internal/adapters/smtp.go`: SMTP STARTTLS or implicit TLS, display name via
  `mail.Address`, error classification, message building
- `templates/newsletter.html`: email HTML (table layout, inline CSS)
- `templates/embed.go`: `//go:embed newsletter.html`
- `api/openapi.yaml`

Endpoints:

- `POST /v1/build-newsletter`: validates title/intro/sections (including
  absolute http/https URLs, category enum, max lengths), renders deterministic
  HTML. Categories map to subtle pill colors; first section gets featured card
  styling; date/discussion link render as small meta text; optional
  discussion summary renders as a callout; optional `related` links (max 2,
  unique IDs/URLs, no primary duplicate, note required) render as compact
  "More on this story" links inside the card.
- `POST /v1/send-newsletter`: sends `to`, `subject`, `html` via SMTP. Required
  in workflow; SMTP auth/timeouts/send-uncertain errors are classified.

Config requirements:

- `SMTP_USERNAME`, `SMTP_PASSWORD` required at startup (service fails fast if
  missing).
- `SMTP_HOST` default `smtp-mail.outlook.com`, `SMTP_PORT` 587,
  `SMTP_TLS_MODE` `starttls` or `tls`, `SMTP_FROM` defaults username,
  `SMTP_FROM_NAME` optional display name, `SMTP_TIMEOUT` 30s.
- `NEWSLETTER_PREVIEW_URL` default production preview URL.
- HTML escaping is done by `html/template`; never build HTML with string
  concatenation.

### `internal/platform/`

- `httpserver.Handler` / `NewHandlerWithRoutes`: health endpoints
  (`/healthz`, `/readyz`), correlation middleware, request logging, route
  registration.
- `httpserver.WriteError` / `WriteJSON`: standard error envelope and JSON.
- `httpserver.ValidateCorrelation`: header presence/length/UUID validation.
- `httpserver.Run` / `RunWithOptions`: server timeouts and graceful shutdown;
  `llm-service` raises `WriteTimeout` to `LLM_TIMEOUT + 10s`.
- `httpclient.New` / `PropagateCorrelation`: outbound timeouts/header copy.
- `logging.New`: JSON `slog.Logger` with `service`.
- `config.String/Required/Duration`: env parsing helpers.

---

## 6. Node-RED editing conventions

- Flows are tracked in `node-red/flows.json`; settings in
  `node-red/settings.js`. Both are baked into the Node-RED image by
  `infra/docker/Dockerfile.node-red`, so **rebuild the Node-RED image** after
  changing them.
- `settings.js` disables telemetry/update notification and tours; projects are
  disabled. Do not add credentials there or in flow JSON.
- Service URLs come from Compose environment variables
  (`WORKFLOW_SERVICE_URL`, `FETCH_SERVICE_URL`, `LLM_SERVICE_URL`,
  `NEWSLETTER_SERVICE_URL`).
- Workflow configuration env vars: `SOURCES_JSON`, `FEED_URLS` (RSS fallback),
  `NEWSLETTER_TO`, `NEWSLETTER_TITLE`, `MAX_CANDIDATE_ARTICLES`,
  `MAX_CANDIDATES_PER_SOURCE`, `MAX_ARTICLES`, `MAX_CLUSTER_CANDIDATES`,
  `MAX_RELATED_PER_STORY`, `MAX_GROUPED_STORIES`, `MAX_SECURITY_ARTICLES`,
  `SERVICE_RETRY_ATTEMPTS`, `SERVICE_REQUEST_TIMEOUT_MS`.
- Large business transformations belong in Go services, not function nodes.
  Function nodes only prepare HTTP requests/headers, map service responses into
  workflow context, route errors, and choose candidates deterministically.
- All service calls go through the shared retry subflow and carry
  `X-Run-ID` + `X-Step-ID` (create run uses `X-Step-ID` + `Idempotency-Key`).
- Failure handling is centralized in `Prepare Failure` -> `Mark Run Failed`
  plus debug output. Keep error paths explicit.
- After hand-editing flows JSON, validate function syntax and JSON:

```sh
node -e 'JSON.parse(require("fs").readFileSync("node-red/flows.json","utf8"))'
node - <<'NODE'
const fs = require("fs");
const nodes = JSON.parse(fs.readFileSync("node-red/flows.json", "utf8"));
for (const node of nodes) {
  if (node.type === "function") new Function("msg", "env", "node", node.func);
}
console.log("node-red functions parse ok");
NODE
node --check node-red/settings.js
```

Node-RED node IDs are stable strings (e.g. `300000000000000e`). When adding or
re-wiring nodes, keep `id`, `z` (tab/subflow id), `wires`, and function outputs
consistent. Prefer editing through the Node-RED editor and exporting/formatting,
or careful programmatic JSON edits.

---

## 7. Common change recipes

### Add or change a service endpoint

1. Update the service's `api/openapi.yaml` first (request/response/errors).
2. Add transport DTOs and handler in `internal/api/handlers.go`; validate
   correlation headers, decode with body limit, map DTOs to service input.
3. Implement/validate application logic in `internal/service`.
4. Add or change adapter code in `internal/adapters` (and repository if stateful).
5. Map errors to the standard envelope with stable `code` and `retryable`.
6. Add service tests (fake adapter) and handler tests (httptest + fake service).
7. Run `go test ./services/<service>/...` and `make check`.
8. If Node-RED calls it, update `node-red/flows.json` prepare/send nodes and
   any state persistence step; check flow syntax and rebuild Node-RED.

### Add a fetch source type

1. Add fields to `domain.Source` and API `sourceInput`/OpenAPI schema.
2. Add validation/limit defaults and dedupe merge behavior in
   `fetch-service/internal/service`.
3. Extend `service.Fetcher` interface and implement in
   `adapters/fetcher.go` (or a new adapter file); preserve SSRF-safe `get`.
4. Map to normalized `domain.Article` (canonical URL, deterministic ID,
   metadata, content cap).
5. Add adapter/service tests with `httptest` fake JSON/XML.
6. Document the source config in `node-red/README.md`, `infra/env.example`,
   and `docs/deployment.md` if env-facing.

### Change prompts / LLM models

1. Add a new prompt file `prompts/<capability>/vN+1.md`; don't silently rewrite
   released behavior (old versions remain usable).
2. Set the capability default version in `llm-service/internal/service`
   (`DefaultRankPromptVersion` / `DefaultSummarizePromptVersion`).
3. Update validation for new response fields and keep strict schema checks.
4. Add tests for both success and malformed output.
5. Never put secrets or provider SDK types in prompts or service layer.

### Change newsletter HTML / categories

1. Edit `services/newsletter-service/templates/newsletter.html` (table layout,
   inline CSS, system fonts, explicit light color scheme, no external fonts).
2. If new section fields are needed: update `domain.Section`, API
   `sectionInput`, `validateAndNormalize`, OpenAPI, and Node-RED
   `Prepare Build Newsletter` mapping.
3. Category labels/colors live in `categoryStyles` in
   `newsletter-service/internal/service/service.go`; keep validation and email
   labels in sync.
4. Update `renderer_test.go` for escaping/determinism and any new markup.
5. Remember: email clients strip/limit CSS; keep critical layout in tables and
   avoid JS/flexbox/grid. Do not add dynamic timestamps if determinism matters.

### Change workflow state shape

1. State is opaque JSONB in `workflow-service`; update Node-RED persist step
   (`PATCH state` with complete top-level key) and downstream prepare nodes.
2. Update `docs/reference-workload.md` state example and workflow docs if
   semantics change.
3. Remember updates replace top-level keys only; terminal runs reject state
   updates; keep state reasonably sized (body limit configurable via
   `MAX_REQUEST_BODY_BYTES`).

### Add config environment variable

1. Read it in the relevant `services/<service>/internal/config/config.go` with
   `platformconfig.String/Required/Duration` (or parse explicitly).
2. Add it to `infra/compose.yaml` (and `compose.prod.yaml` if prod-only).
3. Document placeholder in `infra/env.example`; never add real secrets.
4. Update `docs/deployment.md` / README / node-red README as appropriate.
5. Recreate affected containers in production; env changes do not require
   rebuilding unless code/Dockerfile/flows changed.

### Add a PostgreSQL migration (`workflow-service`)

1. Add next SQL file in `services/workflow-service/migrations/`
   (e.g. `002_...sql`); it is embedded automatically by `embed.go`.
2. Migrations run at startup in sorted filename order and are tracked in
   `schema_migrations`.
3. The runner splits files on `;` and runs each statement; keep migration SQL
   simple/deterministic, test on a disposable PostgreSQL container.
4. Update repository queries/domain tests as needed.

### Add a Node-RED workflow step

1. Add a prepare function node setting `msg.workflow.currentStep`, `msg.method`,
   `msg.url`, `msg.headers` (`Content-Type`, `X-Run-ID`, `X-Step-ID`), and
   `msg.payload`.
2. Add a `subflow:2000000000000001` (`Call Service with Retry`) instance with
   success and failure outputs wired (`failure -> 3000000000000019 Prepare Failure`).
3. Add any needed response mapping/persist function and re-wire the chain.
4. Validate flow JSON/functions; rebuild Node-RED image; test failure branch
   and retry behavior.

---

## 8. Gotchas and hard-won details

- **Not every layer always needs a new abstraction.** Follow
  `docs/engineering-principles.md`: smallest sound change first.
- **Do not share domain models or DTOs** between services or in
  `internal/platform`.
- **Workflow state update = top-level replace**, not deep merge; JSONB arrays
  are replaced wholesale.
- **Article IDs are content-derived**; changing canonicalization changes IDs
  and can affect dedupe; add tests when touching URL normalization.
- **Deduplication merges metadata** from HN/Lobsters/RSS; preserve tags,
  engagement, discussion URL, and longer content.
- **Enrichment is best-effort and selected-only**: only top `MAX_ARTICLES` are
  enriched; page fetch failures keep original content. Do not make page fetch
  failures fail the workflow.
- **LLM IDs use short aliases** (`a1`...); never pass full 64-char hashes to
  models if avoidable. Validate every returned ID/schema/length.
- **LLM output validation is intentional and strict**; malformed output
  returns retryable `llm_invalid_output` so Node-RED retries. Meta-commentary
  about extraction/metadata is rejected rather than shown to readers.
- **SMTP send is required**; failures can fail the run. Errors after message
  write/close are marked `email_send_uncertain` non-retryable to avoid
  duplicates. SMTP credentials are server-side env only.
- **Node-RED retries must not duplicate work**; scheduled runs use deterministic
  idempotency keys; run creation is idempotent; state persists replace values.
- **Caddy routes**:
  - `/oauth2/*` -> oauth2-proxy
  - `/v1/newsletter/latest` -> workflow-service (SSO protected)
  - all else -> Node-RED (SSO protected)
  - only Caddy publishes ports 80/443; Node-RED binds localhost host port only.
- **SSO allowlist**: `oauth2-proxy` uses `authenticated-emails.txt`; never set
  `--email-domain=*` (it bypasses the allowlist). Keep the emails file readable
  by the oauth2-proxy container user (`644`) and ignored by git.
- **Secrets**: `infra/.env`, `infra/oauth2-proxy/authenticated-emails.txt`, and
  provider keys are never committed. Use `infra/env.example` placeholders only.
- **Deployment**: `make prod-up` uses `compose.yaml` + `compose.prod.yaml` and
  preserves named volumes (`postgres-data`, `caddy-data`, `caddy-config`).
  Rebuild Node-RED after changing flows/settings; rebuild Go services after
  code changes (`up -d --build --force-recreate ...`).
- **Local files**: `newsletter.html` may exist as an exported preview and is
  untracked; do not commit it.

---

## 9. Quick verification commands

```sh
# Targeted service tests while developing
go test ./services/workflow-service/...
go test ./services/fetch-service/...
go test ./services/llm-service/...
go test ./services/newsletter-service/...
go test ./internal/platform/...

# Full pre-completion gate (same set production CI should run)
make check
# = gofmt check, go vet, go test -race, Redocly contract validation, compose config

# Build all service binaries
make build

# Production stack (VPS)
make prod-up
make prod-logs
make prod-down

# PostgreSQL backup script
scripts/backup-postgres.sh --help
```

Production endpoints:

- Node-RED UI: `https://automation.youssef.here` (Google SSO)
- Latest newsletter HTML: `https://automation.youssef.here/v1/newsletter/latest`
- Health: each Go service exposes `/healthz` and `/readyz` on the internal
  Compose network.
