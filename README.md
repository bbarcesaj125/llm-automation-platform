# LLM Automation Platform

Extensible automation platform orchestrated by Node-RED with bounded Go
capability services and PostgreSQL durable state. The newsletter workflow is
the first reference workload.

## Prerequisites

- Go 1.27.x
- Docker with Compose
- Node.js/npx (used by `make validate-contracts`)

## Quick start

```sh
cp infra/env.example infra/.env
make up
make check
```

- Node-RED: <http://127.0.0.1:1880> (bound to localhost only)
- Internal Go services are reachable only on the Compose network.
- `make logs` follows logs; `make down` stops the stack.

## Current status

- `workflow-service` implements run creation/retrieval, atomic top-level state
  updates, lifecycle transitions, PostgreSQL migrations, and idempotent run
  creation.
- `fetch-service` implements RSS/Atom, Hacker News Algolia, and Lobsters JSON
  ingestion with SSRF protections, canonical URL deduplication, metadata
  merging, and deterministic article IDs.
- Selected primary articles are enriched with extracted page content when
  source excerpts are sparse; Hacker News and Lobsters discussion excerpts are
  collected for substantive discussion summaries.
- `llm-service` implements OpenRouter ranking, story clustering, and
  summarization with versioned prompts (v3 ranking with category classification,
  v1 story clustering, v10 summarization with substantive discussion takeaways,
  categories, a personal editorial intro, email subject/preheader metadata, and
  extraction-leak guards) and structured-output validation.
- Semantic story grouping collapses same-event articles into one card with
  optional "More on this story" links, capped by `MAX_GROUPED_STORIES`.
- `newsletter-service` implements deterministic HTML rendering with escaped
  content.
- Node-RED contains the newsletter reference workflow with manual and scheduled
  triggers, correlation headers, explicit persist steps, failure handling, and
  a shared retry subflow.
- The latest rendered newsletter is available behind SSO at
  `/v1/newsletter/latest`.
- Email delivery is handled by `newsletter-service` using configurable SMTP
  credentials.
- Set `SOURCES_JSON`, `NEWSLETTER_TO`, and SMTP settings in `infra/.env` before
  triggering the workflow from Node-RED. Legacy `FEED_URLS` remains as an RSS
  fallback when `SOURCES_JSON` is empty.

## Commands

| Command | Purpose |
| --- | --- |
| `make up` | Build images and start the Compose stack |
| `make down` | Stop the stack |
| `make logs` | Follow service logs |
| `make test` | Fast unit tests without Docker |
| `make check` | Formatting check, vet, race tests, contract validation, Compose config validation |
| `make build` | Build Go service binaries into `bin/` |
| `make fmt` | Format Go code |

## Layout

See `AGENTS.md` for the repository layout and documentation map. Key docs:

- `docs/architecture.md` - boundaries, ownership, runtime, non-goals
- `docs/workflow.md` - run model, lifecycle, state updates, retries/idempotency
- `docs/api-conventions.md` - HTTP, IDs, correlation headers, errors, timeouts
- `docs/engineering-principles.md` - smallest sound change, idiomatic Go, dev workflow
- `docs/code-guide.md` - codebase mental model, conventions, manual change recipes
- `docs/decisions/` - accepted ADRs
- `docs/deployment.md` - VPS deployment with Caddy and Google SSO
- `docs/reference-workload.md` - newsletter reference flow and acceptance criteria

## Deployment notes

Docker Compose is the deployment target for the Debian/OVH VPS. Keep internal
services unexposed; only bind Node-RED to localhost or publish it through a
controlled TLS reverse proxy and firewall. Replace default credentials in
`infra/.env` on the VPS and never commit secrets.

## License

MIT License. See [LICENSE](LICENSE).
