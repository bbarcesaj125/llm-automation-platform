#!/usr/bin/env bash

# =============================================================================
# Guided Debian VPS deployment for the LLM automation platform.
# Run as a normal user with sudo access (for example: debianus).
# =============================================================================
set -euo pipefail
trap 'echo "[ERROR] Deployment setup failed at line $LINENO" >&2' ERR

# --- Configuration defaults ---
DOMAIN_DEFAULT="automation.youssef.here"
REPO_URL="https://github.com/bbarcesaj125/llm-automation-platform.git"
DEPLOY_DIR="${DEPLOY_DIR:-/opt/llm-automation-platform}"
FEED_URLS_DEFAULT="https://hnrss.org/frontpage, https://lobste.rs/rss, https://dev.to/feed, https://feeds.arstechnica.com/arstechnica/index, https://github.blog/feed/, https://blog.cloudflare.com/rss/, https://simonwillison.net/atom/everything/, https://go.dev/blog/feed.atom, https://kubernetes.io/feed.xml, https://martinfowler.com/feed.atom"

# --- Helpers ---
ask() {
  local var_name="$1" prompt_text="$2" default_value="${3:-}" input
  if [ -n "$default_value" ]; then
    read -r -p "$prompt_text [$default_value]: " input
    input="${input:-$default_value}"
  else
    while :; do
      read -r -p "$prompt_text: " input
      [ -n "$input" ] && break
      echo "Value is required." >&2
    done
  fi
  printf -v "$var_name" '%s' "$input"
}

ask_secret() {
  local var_name="$1" prompt_text="$2" input
  while :; do
    read -r -s -p "$prompt_text: " input
    printf '\n' >&2
    [ -n "$input" ] && break
    echo "Value is required." >&2
  done
  printf -v "$var_name" '%s' "$input"
}

section() {
  printf '\n== %s ==\n' "$1"
}

if [ "${EUID:-$(id -u)}" -eq 0 ]; then
  echo "Run this script as a normal user (for example debianus), not as root." >&2
  exit 1
fi
if ! command -v sudo >/dev/null 2>&1; then
  echo "sudo is required." >&2
  exit 1
fi
sudo -v

# --- System packages and Docker ---
section "Checking system dependencies"

if ! command -v curl >/dev/null 2>&1 || ! command -v git >/dev/null 2>&1; then
  sudo apt-get update
  sudo apt-get install -y ca-certificates curl git
fi

DOCKER_OK=false
if command -v docker >/dev/null 2>&1 && (docker compose version >/dev/null 2>&1 || sudo docker compose version >/dev/null 2>&1); then
  DOCKER_OK=true
fi

if [ "$DOCKER_OK" != true ]; then
  section "Installing Docker Engine and Compose plugin"
  sudo apt-get update
  sudo apt-get install -y ca-certificates curl gnupg git
  sudo install -m 0755 -d /etc/apt/keyrings
  if [ ! -f /etc/apt/keyrings/docker.gpg ]; then
    curl -fsSL https://download.docker.com/linux/debian/gpg | sudo gpg --dearmor -o /etc/apt/keyrings/docker.gpg
    sudo chmod a+r /etc/apt/keyrings/docker.gpg
  fi
  echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/debian $(. /etc/os-release && echo "$VERSION_CODENAME") stable" | sudo tee /etc/apt/sources.list.d/docker.list >/dev/null
  sudo apt-get update
  sudo apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
  sudo systemctl enable --now docker
  sudo usermod -aG docker "$USER" || true
fi

if docker info >/dev/null 2>&1; then
  DOCKER=(docker)
else
  DOCKER=(sudo docker)
fi

# --- Repository checkout ---
section "Preparing repository"
if [ -d "$DEPLOY_DIR/.git" ]; then
  echo "Updating existing checkout at $DEPLOY_DIR"
  git -C "$DEPLOY_DIR" pull --ff-only
else
  sudo mkdir -p "$DEPLOY_DIR"
  sudo chown "$USER:$(id -gn)" "$DEPLOY_DIR"
  git clone "$REPO_URL" "$DEPLOY_DIR"
fi
cd "$DEPLOY_DIR"

# --- Configuration ---
section "Configuring production environment"
ENV_FILE="infra/.env"
SKIP_CONFIG=0
if [ -f "$ENV_FILE" ]; then
  ask REPLY "infra/.env already exists. Overwrite it with guided values? [y/N]" "N"
  if [[ ! "$REPLY" =~ ^[Yy]$ ]]; then
    SKIP_CONFIG=1
  fi
fi

if [ "$SKIP_CONFIG" -ne 1 ]; then
  ask DOMAIN "Domain" "$DOMAIN_DEFAULT"
  if [[ ! "$DOMAIN" =~ ^[A-Za-z0-9.-]+$ ]]; then
    echo "Invalid domain name." >&2
    exit 1
  fi

  cat <<EOF

Readiness check before continuing:
1. In Google Cloud Console, create an OAuth client ID of type "Web application".
2. Add this Authorized redirect URI:
   https://$DOMAIN/oauth2/callback
3. Ensure your Google account is added as a test user on the consent screen
   (or publish the app for long-lived access).

EOF
  ask ALLOWED_EMAIL "Allowed Google account email"
  if [[ "$ALLOWED_EMAIL" != *@*.* ]]; then
    echo "Please enter a valid email address." >&2
    exit 1
  fi

  ask OAUTH2_PROXY_CLIENT_ID "Google OAuth Client ID"
  ask_secret OAUTH2_PROXY_CLIENT_SECRET "Google OAuth Client Secret"
  ask_secret OPENROUTER_API_KEY "OpenRouter API key"
  ask FEED_URLS "Comma-separated RSS/Atom feed URLs" "$FEED_URLS_DEFAULT"

  POSTGRES_PASSWORD="$(openssl rand -hex 24)"
  OAUTH2_PROXY_COOKIE_SECRET="$(openssl rand -base64 32)"

  umask 077
  TMP_ENV="$(mktemp infra/.env.XXXXXX)"
  while IFS= read -r line || [ -n "$line" ]; do
    key="${line%%=*}"
    case "$key" in
      DOMAIN) value="$DOMAIN" ;;
      OAUTH2_PROXY_CLIENT_ID) value="$OAUTH2_PROXY_CLIENT_ID" ;;
      OAUTH2_PROXY_CLIENT_SECRET) value="$OAUTH2_PROXY_CLIENT_SECRET" ;;
      OAUTH2_PROXY_COOKIE_SECRET) value="$OAUTH2_PROXY_COOKIE_SECRET" ;;
      POSTGRES_PASSWORD) value="$POSTGRES_PASSWORD" ;;
      OPENROUTER_API_KEY) value="$OPENROUTER_API_KEY" ;;
      FEED_URLS) value="$FEED_URLS" ;;
      *) printf '%s\n' "$line"; continue ;;
    esac
    printf '%s=%s\n' "$key" "$value"
  done < infra/env.example > "$TMP_ENV"
  chmod 600 "$TMP_ENV"
  mv "$TMP_ENV" "$ENV_FILE"

  umask 077
  printf '%s\n' "$ALLOWED_EMAIL" > infra/oauth2-proxy/authenticated-emails.txt
  chmod 600 infra/oauth2-proxy/authenticated-emails.txt
fi

# --- Firewall hints ---
section "Checking firewall"
NFT_BIN="$(command -v nft 2>/dev/null || true)"
if [ -z "$NFT_BIN" ] && [ -x /usr/sbin/nft ]; then NFT_BIN=/usr/sbin/nft; fi
if [ -z "$NFT_BIN" ] && [ -x /sbin/nft ]; then NFT_BIN=/sbin/nft; fi
UFW_BIN="$(command -v ufw 2>/dev/null || true)"
if [ -z "$UFW_BIN" ] && [ -x /usr/sbin/ufw ]; then UFW_BIN=/usr/sbin/ufw; fi
if [ -n "$NFT_BIN" ]; then
  echo "nftables detected ($NFT_BIN). Ensure your input chain allows TCP 22, 80, and 443."
  echo "Inspect your rules with:"
  echo "  sudo $NFT_BIN list ruleset"
  echo "If your table is 'inet filter' with chain 'input', add:"
  echo "  sudo $NFT_BIN add rule inet filter input tcp dport 80 accept"
  echo "  sudo $NFT_BIN add rule inet filter input tcp dport 443 accept"
  echo "For Docker forwarding, also allow bridge traffic in the forward chain:"
  echo "  sudo $NFT_BIN add rule inet filter forward iifname \"docker0\" accept"
  echo "  sudo $NFT_BIN add rule inet filter forward oifname \"docker0\" accept"
  echo "  sudo $NFT_BIN add rule inet filter forward iifname \"br-*\" accept"
  echo "  sudo $NFT_BIN add rule inet filter forward oifname \"br-*\" accept"
  echo "Persist the rules in /etc/nftables.conf and reload with:"
  echo "  sudo systemctl reload nftables"
  echo "The script does not modify nftables automatically to avoid locking you out."
elif [ -n "$UFW_BIN" ]; then
  if sudo ufw status 2>/dev/null | grep -q "Status: active"; then
    echo "UFW is active; allowing OpenSSH, 80/tcp, and 443/tcp."
    sudo ufw allow OpenSSH
    sudo ufw allow 80/tcp
    sudo ufw allow 443/tcp
  else
    echo "UFW is installed but inactive; leaving firewall configuration unchanged."
  fi
else
  echo "nft/ufw not found in PATH or /usr/sbin. Ensure TCP 22, 80, and 443 are reachable."
fi

if command -v ss >/dev/null 2>&1; then
  if sudo ss -ltn '( sport = :80 or sport = :443 )' 2>/dev/null | grep -q LISTEN; then
    echo "WARNING: something is already listening on port 80 or 443. Caddy may fail to start." >&2
  fi
fi

# --- Validate and start ---
section "Starting production stack"
"${DOCKER[@]}" compose -f infra/compose.yaml -f infra/compose.prod.yaml config --quiet
"${DOCKER[@]}" compose -f infra/compose.yaml -f infra/compose.prod.yaml up -d --build

section "Waiting for Node-RED"
for _ in $(seq 1 60); do
  if curl -fsS http://127.0.0.1:1880 >/dev/null 2>&1; then
    break
  fi
  sleep 2
done

section "Deployment complete"
cat <<EOF

URL: https://$DOMAIN
OAuth redirect URI must be: https://$DOMAIN/oauth2/callback
Allowed emails file: $DEPLOY_DIR/infra/oauth2-proxy/authenticated-emails.txt

View logs:
  cd $DEPLOY_DIR
  sudo docker compose -f infra/compose.yaml -f infra/compose.prod.yaml logs -f

Update later:
  cd $DEPLOY_DIR
  git pull --ff-only
  sudo docker compose -f infra/compose.yaml -f infra/compose.prod.yaml up -d --build

If Docker was newly installed, log out and back in before running Docker
without sudo.
EOF
