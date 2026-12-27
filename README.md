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
- `fetch-service`, `llm-service`, and `newsletter-service` currently expose
  `/healthz` and `/readyz`; their capability endpoints are implemented next.
- `llm-service` configuration is wired for OpenRouter via `OPENROUTER_API_KEY`,
  `OPENROUTER_BASE_URL`, `LLM_MODEL`, and `LLM_TIMEOUT`.
- Versioned prompts, Node-RED settings/placeholder flow, and Compose
  infrastructure are in place.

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
- `docs/decisions/` - accepted ADRs
- `docs/reference-workload.md` - newsletter reference flow and acceptance criteria

## Deployment notes

Docker Compose is the deployment target for the Debian/OVH VPS. Keep internal
services unexposed; only bind Node-RED to localhost or publish it through a
controlled TLS reverse proxy and firewall. Replace default credentials in
`infra/.env` on the VPS and never commit secrets.
