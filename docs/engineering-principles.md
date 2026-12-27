# Engineering Principles

## Scope

These principles apply to code, contracts, workflows, and documentation in this
repository. They complement `AGENTS.md` and the domain-specific docs.

## Smallest sound change

- Satisfy the requirement with the smallest coherent change.
- Prefer modifying an existing function, package, endpoint, adapter, or service
  before introducing a new abstraction, dependency, endpoint, or service.
- Do not opportunistically refactor unrelated code or add speculative
  extensibility.
- The smallest change must still preserve correctness, explicit boundaries,
  tests, and affected documentation/contracts. It is not permission to cut
  corners.
- Justify any new abstraction, dependency, interface, service, or
  infrastructure component.
- If the smallest diff would create a boundary violation or lasting design
  debt, stop and surface the trade-off instead of silently taking either
  extreme.

## Idiomatic Go

- Keep code simple and boring. Prefer explicit, readable standard-library code
  over clever or generic solutions.
- Prefer composition over inheritance and small focused packages over large
  utility packages.
- Prefer concrete types unless an interface is needed at a boundary or for
  testing. Define interfaces where they are consumed, keep them small, and
  avoid interfaces with only one implementation unless they cross a real
  boundary.
- Start with the standard library: `net/http` and modern `ServeMux`, `log/slog`,
  `context`, `errors`, `testing`. Use `pgx` and SQL for PostgreSQL; avoid ORMs.
- Pass `context.Context` through request-scoped and external calls. Respect
  cancellation and set explicit timeouts.
- Wrap errors with useful context internally; map them to the stable API error
  envelope at transport boundaries. Do not panic for normal failure modes or
  expose secrets/internal details.
- Avoid goroutines without clear ownership and lifecycle. Keep concurrency as
  simple as the requirement allows.
- Keep dependencies explicit: inject adapters/clients/config instead of using
  package globals. Keep domain models local to each service.
- Test behavior at meaningful seams: unit tests for application logic,
  `httptest` for HTTP behavior, fakes for external providers, and the race
  detector where concurrency exists. Do not test implementation details.
- Comments explain why, not what. Do not add abstractions or layers merely to
  follow a pattern.

## Development workflow

The repository uses a small root `Makefile` and a short `README.md` so the
development loop is explicit and repeatable.

Standard targets (implemented during scaffolding):

- `make up` - start the Compose stack
- `make down` - stop the stack
- `make logs` - follow service logs
- `make test` - fast unit tests without Docker
- `make check` - pre-completion gate: formatting check, `go vet`, tests,
  contract validation, and Compose config validation
- `make build` - build Go service binaries
- `make fmt` - format Go code during development

Use two loops:

1. Fast loop: targeted `go test ./services/<service>/...` and `go run` for the
   active service.
2. Integration loop: `make up` for service-to-service, PostgreSQL, and
   Node-RED checks.

Keep tooling minimal:

- no per-service Makefiles
- do not add hot-reload tooling until manual iteration speed is a real problem
- do not add extra linters or scripts unless a concrete gap requires them
- no complicated bootstrap scripts; README setup steps are enough initially

`make check` is the standard pre-completion gate when available. Report
targeted checks separately from broader checks in the completion report.
