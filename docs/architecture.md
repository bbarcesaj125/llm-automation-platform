# Architecture

## Purpose

The project is an extensible automation platform demonstrated by a newsletter
workflow.

The architecture intentionally separates orchestration, capabilities, and
durable state so that future agentic workflows can reuse the same capabilities.

## Layers

```text
Agentic / reasoning layer (future)
              |
              v
           Node-RED
      workflow orchestrator
       /      |      \
      v       v       v
  fetch-  llm-    newsletter-
  service service service
      (stateless capability services)
              |
              v  explicit state persistence via Node-RED
      workflow-service
              |
              v
          PostgreSQL
```

The diagram is conceptual. Services may evolve as requirements become clearer.

## Ownership

| Component | Owns | Does not own |
| --- | --- | --- |
| Node-RED | sequencing, branching, retries, scheduling, workflow-level decisions, future pause/resume, correlation IDs for steps | system of record for durable state, domain logic |
| workflow-service | durable run lifecycle and run state, PostgreSQL schema and migrations for run state | workflow sequencing, domain ranking/rendering logic |
| fetch-service | acquisition and normalization of external content, future web search adapter, SSRF-safe fetching | run state persistence |
| llm-service | provider abstraction, prompt loading/execution, ranking, summarization, structured generation | durable state, workflow orchestration |
| newsletter-service | final newsletter rendering, templates, deterministic formatting, output validation | content acquisition or ranking |
| PostgreSQL | durable application state owned by workflow-service | workflow logic |

Capability services (`fetch-service`, `llm-service`, `newsletter-service`) are
stateless: inputs arrive in the request, results are returned, and Node-RED
persists results through `workflow-service`. `workflow-service` is the sole
writer of run state.

## Services

### workflow-service

Owns durable run state and run lifecycle.

It is a persistence/application service, not the workflow engine.

Responsibilities:
- create and retrieve runs
- update durable run state
- transition run lifecycle status
- support future paused/approval states without coupling Node-RED to the DB
- own PostgreSQL schema and migrations for run state

### fetch-service

Owns acquisition and normalization of external content.

Responsibilities:
- RSS/Atom ingestion
- Hacker News Algolia and Lobsters JSON source adapters
- HTTP fetching with SSRF-safe URL policy
- canonical URL normalization, cross-source deduplication, and metadata merge
- best-effort article page extraction (local readability extraction with
  heuristic fallback) and Hacker News discussion excerpts for selected articles
- scraping adapters where required
- normalization into an internal article representation
- source-specific concerns
- future web search adapter (`search_web`)

### llm-service

Owns LLM execution and text-processing capabilities.

Responsibilities:
- provider abstraction
- prompt loading from repository prompt artifacts
- ranking
- summarization
- structured generation
- provider-specific integration details

### newsletter-service

Owns final newsletter representation.

Responsibilities:
- rendering
- HTML templates
- deterministic formatting
- output validation
- safe escaping/sanitization of untrusted content
- email delivery through the configured SMTP provider

Do not create separate services for ranking, prompts, articles, agents, etc.
unless a concrete requirement creates a meaningful independent boundary.

## Orchestration

Node-RED owns:

- sequencing
- branching
- retries
- scheduling
- workflow-level decisions
- future human pauses/resumptions
- step correlation IDs

A normal V1 flow is:

```text
Create Run
   |
Fetch
   |
Persist Articles
   |
Rank
   |
Persist Ranking
   |
Summarize
   |
Persist Summaries
   |
Build Newsletter
   |
Persist HTML
   |
Complete Run
```

Service calls carry correlation headers and explicit timeouts. Node-RED persists
durable state only through `workflow-service` and decides whether to retry based
on the service error classification (`retryable`). See
`docs/api-conventions.md` for the HTTP contract conventions and
`docs/workflow.md` for run and retry semantics.

## Agentic evolution

The platform should eventually expose bounded capabilities to an agent:

- `fetch_articles` - `fetch-service`
- `search_web` - `fetch-service` (future)
- `rank_articles` - `llm-service`
- `summarize_articles` - `llm-service`
- `get_run_state` - `workflow-service`
- `build_newsletter` - `newsletter-service`

The agent may choose tools dynamically, but those tools remain implemented by
the platform services.

This keeps the infrastructure deterministic while allowing bounded autonomy.

## Communication

V1 uses synchronous HTTP/JSON with explicit timeouts.

Do not add NATS, RabbitMQ, Kafka, or another broker until requirements justify
long-running jobs, durable asynchronous execution, parallel work, or other
capabilities that HTTP orchestration cannot reasonably provide.

Correlation, idempotency, error envelopes, and identifier conventions are
defined in `docs/api-conventions.md`.

## State

Initial workflow state may be stored as JSONB in `workflow-service`:

```json
{
  "articles": [],
  "ranked_articles": [],
  "story_clusters": [],
  "summaries": [],
  "newsletter": {
    "html": ""
  }
}
```

Node-RED updates state explicitly through `workflow-service`; capability
services do not write run state directly. State updates replace complete
top-level keys atomically (see `docs/workflow.md`).

Normalize data later when access patterns or lifecycle requirements justify it.

## Runtime and deployment

- Local development and the Debian/OVH VPS deployment use Docker Compose
  (`infra/compose.yaml`).
- PostgreSQL uses a persistent volume and a healthcheck.
- Go services run on the internal Compose network and do not publish public
  host ports.
- Only Node-RED is exposed externally as required, behind controlled access
  and HTTPS/reverse proxy/firewall as appropriate for the VPS.
- Services expose `/healthz` and `/readyz` for Compose healthchecks.
- Configuration is supplied through environment variables; `infra/env.example`
  documents required variables without secrets.
- Secrets and provider credentials are never committed to the repository.

## Security

- Services are internal by default; expose only Node-RED as necessary.
- `fetch-service` must restrict URLs/schemes and guard against SSRF (private,
  loopback, and link-local targets, redirect and response-size limits).
- External content sent to LLMs is untrusted input; prompt-injection concerns
  must not let content select tools or trigger side effects.
- `newsletter-service` must escape/sanitize untrusted or LLM-generated content
  in HTML output.
- Never log secrets, credentials, or sensitive prompt content.

## V1 non-goals

- message broker or durable asynchronous execution
- approval UI or approval service
- autonomous agent runtime
- CQRS or event sourcing
- shared domain models or shared service packages
- normalized domain tables until justified by access patterns or retention

## Cross-cutting conventions

Workflow-related calls carry:

- `X-Run-ID`
- `X-Step-ID`

Logs correlate these identifiers. See `docs/api-conventions.md`.

External operations use explicit timeouts and are designed to be safe to retry
where practical.
