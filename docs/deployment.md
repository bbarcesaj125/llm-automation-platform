# Deployment

## Guided VPS script

For a fresh Debian 13 VPS, copy `scripts/deploy-vps.sh` and run it as your
normal user (`debianus`):

```sh
scp scripts/deploy-vps.sh debianus@<vps-ip>:~/
ssh debianus
chmod +x ~/deploy-vps.sh
~/deploy-vps.sh
```

Prepare the Google OAuth web client and its redirect URI first; the script
prompts for the remaining values and writes `infra/.env` and the allowed-email
file with permissions `600`.

## Production topology

```text
Internet
   |
   v
Caddy container (:80/:443, automatic HTTPS)
   |-- /oauth2/* ----------> oauth2-proxy -> Google OAuth
   |
   |-- forward_auth check -> oauth2-proxy
   |
   +-- authenticated -------> node-red:1880 (internal network)
                              |
                              +--> Go services + PostgreSQL (internal network)
```

Only Caddy publishes host ports. Node-RED remains bound to `127.0.0.1:1880`
locally, and internal services/database stay on the Compose network.

## Prerequisites

- Debian 13 VPS reachable via `ssh debianus`
- Domain DNS record:
  - `A` record for `automation.youssef.here` pointing to the VPS IPv4
  - optional `AAAA` record if IPv6 is configured
- Google account and Google Cloud project

Check DNS from your workstation:

```sh
dig +short automation.youssef.here
```

## Google OAuth setup

In Google Cloud Console:

1. Create or select a project.
2. Configure the OAuth consent screen for an external app and add your Google
   account as a test user, or publish the app when ready for long-lived access.
3. Create credentials -> OAuth client ID -> Web application.
4. Add this Authorized redirect URI:
   ```text
   https://automation.youssef.here/oauth2/callback
   ```
5. Save the client ID and client secret for `infra/.env`.

## VPS setup

Run these commands on the VPS through `ssh debianus` as needed:

### Install Docker

```sh
sudo apt-get update
sudo apt-get install -y ca-certificates curl gnupg
sudo install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/debian/gpg | sudo gpg --dearmor -o /etc/apt/keyrings/docker.gpg
sudo chmod a+r /etc/apt/keyrings/docker.gpg
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/debian $(. /etc/os-release && echo "$VERSION_CODENAME") stable" | sudo tee /etc/apt/sources.list.d/docker.list > /dev/null
sudo apt-get update
sudo apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
sudo usermod -aG docker "$USER"
```

Log out and back in after `usermod` so the Docker group applies.

### Clone the repository

```sh
sudo mkdir -p /opt/llm-automation-platform
sudo chown "$USER":"$USER" /opt/llm-automation-platform
git clone https://github.com/bbarcesaj125/llm-automation-platform.git /opt/llm-automation-platform
cd /opt/llm-automation-platform
```

### Configure secrets

```sh
cp infra/env.example infra/.env
chmod 600 infra/.env
openssl rand -base64 24 | tr -d '\n'
```

Edit `infra/.env` and set production values:

```env
DOMAIN=automation.youssef.here
OAUTH2_PROXY_CLIENT_ID=...
OAUTH2_PROXY_CLIENT_SECRET=...
OAUTH2_PROXY_COOKIE_SECRET=<output of openssl rand -base64 24 | tr -d '\n'>
OAUTH2_PROXY_TRUSTED_PROXY_IP=<Compose automation network subnet, e.g. 172.18.0.0/16>

POSTGRES_USER=automation
POSTGRES_PASSWORD=<strong random password>
POSTGRES_DB=automation

OPENROUTER_API_KEY=<OpenRouter key>
LLM_MODEL=~deepseek/deepseek-flash-latest
SOURCES_JSON=[{"type":"hn","days":7,"min_points":100,"limit":25,"priority":3},{"type":"lobsters","days":7,"limit":25,"priority":3},{"type":"rss","url":"https://feeds.arstechnica.com/arstechnica/index","limit":15,"days":7,"priority":2},{"type":"rss","url":"https://simonwillison.net/atom/everything/","limit":10,"days":7,"priority":2},{"type":"rss","url":"https://www.latent.space/feed","limit":10,"days":7,"priority":2},{"type":"rss","url":"https://newsletter.pragmaticengineer.com/feed","limit":8,"days":7,"priority":2},{"type":"rss","url":"https://blog.cloudflare.com/rss/","limit":8,"days":7,"priority":1},{"type":"rss","url":"https://blog.trailofbits.com/feed/","limit":6,"days":7,"priority":1},{"type":"rss","url":"https://eugeneyan.com/rss/","limit":5,"days":7,"priority":1},{"type":"rss","url":"https://martinfowler.com/feed.atom","limit":5,"days":7,"priority":1}]
MAX_CLUSTER_CANDIDATES=25
MAX_RELATED_PER_STORY=2
MAX_GROUPED_STORIES=3
MAX_SECURITY_ARTICLES=1
NEWSLETTER_TO=<comma-separated recipient emails>
TZ=Europe/Paris

# Outlook/Hotmail SMTP delivery
SMTP_HOST=smtp-mail.outlook.com
SMTP_PORT=587
SMTP_TLS_MODE=starttls
SMTP_USERNAME=<send-from email address>
SMTP_PASSWORD=<SMTP/app password>
SMTP_FROM=<send-from email address>
SMTP_FROM_NAME=Maya Kaya · youssef.here
SMTP_TIMEOUT=30s
```

For Outlook/Hotmail, use the account email as `SMTP_USERNAME`/`SMTP_FROM`
and an app password if your Microsoft account requires one. Never commit the
password.

Create the allowed SSO email list:

```sh
cp infra/oauth2-proxy/authenticated-emails.txt.example infra/oauth2-proxy/authenticated-emails.txt
chmod 600 infra/oauth2-proxy/authenticated-emails.txt
```

Put your Google account email(s) in
`infra/oauth2-proxy/authenticated-emails.txt`, one per line. Only these
accounts are allowed through `oauth2-proxy`.

Do not set `--email-domain=*`: oauth2-proxy treats it as allowing every email
domain and bypasses the authenticated-emails allowlist.

### Firewall

The VPS uses nftables. Inspect the current rules first:

```sh
sudo nft list ruleset
```

Ensure TCP ports `22`, `80`, and `443` are allowed in your input chain. If you
use the common `inet filter` table with `input` and `forward` chains:

```sh
sudo nft add rule inet filter input tcp dport 80 accept
sudo nft add rule inet filter input tcp dport 443 accept
sudo nft add rule inet filter forward iifname "docker0" accept
sudo nft add rule inet filter forward oifname "docker0" accept
sudo nft add rule inet filter forward iifname "br-*" accept
sudo nft add rule inet filter forward oifname "br-*" accept
```

Persist them in `/etc/nftables.conf` (place them before any drop/reject rule)
and validate before reloading:

```sh
sudo nft -c -f /etc/nftables.conf
sudo systemctl reload nftables
```

Do not expose PostgreSQL or internal service ports. Also verify the OVH
firewall/security group allows TCP `22`, `80`, and `443`.

### Docker DNS troubleshooting

If Docker builds fail with `lookup proxy.golang.org ... i/o timeout`, configure
Docker to use reachable DNS servers:

```sh
sudo tee /etc/docker/daemon.json >/dev/null <<'EOF'
{
  "dns": ["1.1.1.1", "8.8.8.8"]
}
EOF
sudo systemctl restart docker
```

Then retry the deployment script. Test with:

```sh
docker run --rm alpine nslookup proxy.golang.org
```

## Deploy

From `/opt/llm-automation-platform`:

```sh
make prod-up
make prod-logs
```

Or directly:

```sh
docker compose -f infra/compose.yaml -f infra/compose.prod.yaml up -d --build
```

Verify:

```sh
docker compose -f infra/compose.yaml -f infra/compose.prod.yaml ps
curl -I https://automation.youssef.here
```

The first request should redirect through Google login, and after sign-in
Node-RED should load.

## Updating

```sh
cd /opt/llm-automation-platform
git pull --ff-only
make prod-up
```

## Operations

- Newsletter preview (behind SSO):
  ```text
  https://automation.youssef.here/v1/newsletter/latest
  ```
- Follow logs: `make prod-logs`
- Docker logs rotate automatically (`json-file`, 10 MB x 3 per service).
- Stop production stack: `make prod-down`

### PostgreSQL backups

Install the included systemd timer on the VPS after deploying:

```sh
cd /opt/llm-automation-platform
sudo cp infra/systemd/llm-automation-backup.service /etc/systemd/system/
sudo cp infra/systemd/llm-automation-backup.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now llm-automation-backup.timer
sudo systemctl start llm-automation-backup.service
```

Backups are written to `/var/backups/llm-automation-platform` in PostgreSQL
custom format and retained for 14 days by default. Override with environment
variables in the service unit if needed.

Restore a backup into a fresh database with `pg_restore`:

```sh
sudo docker compose -f infra/compose.yaml -f infra/compose.prod.yaml exec -T postgres \
  sh -c 'pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists' < backup.dump
```

Secrets belong only in `infra/.env` and
`infra/oauth2-proxy/authenticated-emails.txt`; both are gitignored.
