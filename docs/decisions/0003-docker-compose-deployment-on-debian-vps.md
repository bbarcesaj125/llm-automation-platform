# ADR-0003: Docker Compose deployment on a Debian VPS

- Status: Accepted
- Date: 2026-12-27

## Context

The platform will be deployed on a Debian VPS hosted at OVH. The V1 system
consists of PostgreSQL, Node-RED, and several Go services. Operational
complexity should stay low until requirements justify more infrastructure.

## Decision

Use Docker Compose for local development and VPS deployment:

- `infra/compose.yaml` defines PostgreSQL, Node-RED, and all Go services.
- PostgreSQL uses a persistent volume and healthcheck.
- Go services run on the internal Compose network and publish no public host
  ports.
- Only Node-RED is exposed externally as needed, behind controlled access,
  HTTPS/reverse proxy, and firewall rules as appropriate for the VPS.
- Services expose `/healthz` and `/readyz` for healthchecks.
- Configuration comes from environment variables; `infra/env.example`
  documents required values without secrets. Real secrets live outside the
  repository.
- Service Dockerfiles build from the repository root context using the single
  Go module.
- Do not introduce Kubernetes, Nomad, or another orchestrator without a
  concrete requirement.

## Consequences

### Positive

- Simple, reproducible local and VPS environments.
- Clear network isolation by default.
- Straightforward secret and configuration injection via environment files.

### Negative / Trade-offs

- Single-host Compose has limited high availability and scheduling features.
- Backup, TLS termination, and host firewall setup remain explicit operational
  responsibilities.

## Alternatives considered

- Running services directly with systemd — rejected for V1 because Compose
  keeps dependencies and service networking reproducible.
- Kubernetes or another orchestrator — rejected as premature infrastructure.
