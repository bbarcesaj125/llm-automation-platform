# ADR-0004: Caddy and oauth2-proxy production deployment

- Status: Accepted
- Date: 2026-12-27

## Context

The platform is deployed on a Debian 13 VPS at OVH. Node-RED is the only
service that needs external access. It must be protected by Google SSO with no
local username/password login, and HTTPS should be managed automatically.

## Decision

Add a production Compose override (`infra/compose.prod.yaml`) with:

- **Caddy** for automatic HTTPS and reverse proxying to `node-red:1880`.
- **oauth2-proxy** for Google OAuth forward authentication via Caddy
  `forward_auth`.
- `/oauth2/*` proxied directly to `oauth2-proxy`.
- Authenticated access restricted to emails listed in the gitignored
  `infra/oauth2-proxy/authenticated-emails.txt`.
- Caddy exposing only ports `80` and `443`; internal services and PostgreSQL
  remain on the internal Compose network.
- Caddy certificate/config persistence in named volumes.
- No local application username/password authentication; SSO only.

The domain is configured through `DOMAIN` in `infra/.env`.

## Consequences

### Positive

- HTTPS certificates are automatic and renew through Caddy.
- Node-RED and internal services are not exposed directly.
- Access is restricted to explicitly allowed Google accounts.
- No password hashes or local user database to maintain.

### Negative / Trade-offs

- Deployment depends on Google OAuth and an external identity provider.
- Allowed users must be maintained in a server-side email list.
- Caddy and oauth2-proxy add two lightweight containers.

## Alternatives considered

- Caddy basic auth — rejected because the requirement is SSO and no local
  passwords.
- Tinyauth/Authelia — viable alternatives; oauth2-proxy was selected as the
  explicit SSO forward-auth solution.
- Host-installed Caddy — rejected to keep the production stack reproducible
  through Compose.
