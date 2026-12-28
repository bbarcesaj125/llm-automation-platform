#!/usr/bin/env bash
set -euo pipefail

# Back up the production PostgreSQL database using pg_dump custom format.
# Intended to run as root via systemd on the deployment host.

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
BACKUP_DIR="${BACKUP_DIR:-/var/backups/llm-automation-platform}"
RETENTION_DAYS="${RETENTION_DAYS:-14}"

usage() {
    printf 'Usage: %s [--help]\n' "$(basename "$0")" >&2
    printf '\nEnvironment:\n  BACKUP_DIR       backup directory (default: /var/backups/llm-automation-platform)\n  RETENTION_DAYS   delete backups older than this many days (default: 14)\n' >&2
}

if [[ ${1:-} == "-h" || ${1:-} == "--help" ]]; then
    usage
    exit 0
fi
if (( $# > 0 )); then
    usage
    exit 2
fi

if ! [[ $RETENTION_DAYS =~ ^[0-9]+$ ]] || (( RETENTION_DAYS < 1 )); then
    printf 'Error: RETENTION_DAYS must be a positive integer\n' >&2
    exit 1
fi

if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
    DOCKER=(docker)
elif command -v sudo >/dev/null 2>&1 && sudo docker info >/dev/null 2>&1; then
    DOCKER=(sudo docker)
else
    printf 'Error: Docker is not available or not accessible\n' >&2
    exit 1
fi

COMPOSE=("${DOCKER[@]}" compose -f "$REPO_ROOT/infra/compose.yaml" -f "$REPO_ROOT/infra/compose.prod.yaml")

mkdir -p -- "$BACKUP_DIR"
chmod 700 -- "$BACKUP_DIR"

timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
final_path="$BACKUP_DIR/postgres-${timestamp}.dump"
temp_path="$(mktemp "$BACKUP_DIR/.postgres-backup.XXXXXX")"
trap 'rm -f -- "$temp_path"' EXIT

"${COMPOSE[@]}" exec -T postgres \
    sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc' >"$temp_path"

if [[ ! -s $temp_path ]]; then
    printf 'Error: pg_dump produced an empty backup\n' >&2
    exit 1
fi

chmod 600 -- "$temp_path"
mv -- "$temp_path" "$final_path"
trap - EXIT
printf 'Backup written: %s\n' "$final_path"

find "$BACKUP_DIR" -maxdepth 1 -type f -name 'postgres-*.dump' \
    -mtime +"$RETENTION_DAYS" -delete
printf 'Removed backups older than %s days\n' "$RETENTION_DAYS"
