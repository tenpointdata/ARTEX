#!/usr/bin/env bash
# Backup the ARTEX database (and optionally the data directory) with rotation.
#
# Usage:
#   scripts/backup.sh [--with-data] [--with-keys] [--keep N] [--output-dir DIR]
#
#   --with-data    also archive the artex service's /app/data (worker artifacts,
#                  evidence, traffic) as a tar.gz, read from the running
#                  container, so it works for the named volume and a bind mount
#   --with-keys    also archive /app/keys (jwt.key, secret.key). Without it the
#                  sealed secrets cannot be decrypted after a restore; store the
#                  archive under the same access controls as the keys
#   --keep N       number of db dumps to keep (default 14; data archives rotate
#                  to the same count)
#   --output-dir   where to write (default backups/, relative to the repo root)
#
# The database dump runs inside the postgres compose service, so no psql client
# is needed on the host. Restore:
#   gunzip -c backups/artex-db-<ts>.sql.gz | docker compose exec -T postgres \
#     psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"
# and a data or keys archive into the running container (no task running):
#   docker compose exec -T artex tar -C /app -xzf - < backups/artex-data-<ts>.tar.gz
#   docker compose restart artex
set -euo pipefail
cd "$(dirname "$0")/.."

usage() { sed -n '2,22p' "$0" | sed 's/^# \?//'; }

KEEP=14
OUTPUT_DIR="backups"
WITH_DATA=0
WITH_KEYS=0
while [ $# -gt 0 ]; do
  case "$1" in
    --keep) KEEP="${2:?}"; shift 2 ;;
    --output-dir) OUTPUT_DIR="${2:?}"; shift 2 ;;
    --with-data) WITH_DATA=1; shift ;;
    --with-keys) WITH_KEYS=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "unknown option: $1" >&2; usage >&2; exit 2 ;;
  esac
done
# 0* rejects 0, which would make prune delete the dump this run just wrote, and
# leading zeros, which $((KEEP + 1)) would read as octal.
case "$KEEP" in (*[!0-9]*|''|0*) echo "--keep must be a positive integer" >&2; exit 2 ;; esac

# Compose reads .env for credentials; source it for the dump command too.
if [ -f .env ]; then
  set -a
  # shellcheck disable=SC1091
  . ./.env
  set +a
fi
PGUSER_NAME="${POSTGRES_USER:-artex}"
PGDATABASE_NAME="${POSTGRES_DB:-artex}"

mkdir -p "$OUTPUT_DIR"
TS=$(date -u +%Y%m%dT%H%M%SZ)
DB_OUT="$OUTPUT_DIR/artex-db-$TS.sql.gz"
if [ -e "$DB_OUT" ]; then
  echo "refusing to overwrite $DB_OUT" >&2
  exit 1
fi

if ! docker compose exec -T postgres pg_dump -U "$PGUSER_NAME" "$PGDATABASE_NAME" | gzip > "$DB_OUT"; then
  rm -f "$DB_OUT"
  echo "pg_dump failed (is the stack running?)" >&2
  exit 1
fi
gzip -t "$DB_OUT"
echo "wrote $DB_OUT ($(du -h "$DB_OUT" | cut -f1))"

# archive_dir NAME: tar /app/NAME from inside the running artex container into
# $OUTPUT_DIR/artex-NAME-$TS.tar.gz. The container reads it as root, so files the
# server wrote are readable whatever the host; a tar error fails the backup
# rather than ship a partial archive.
archive_dir() {
  local name="$1" out="$OUTPUT_DIR/artex-$1-$TS.tar.gz"
  # The keys archive is created 0600 from the start, never briefly readable.
  if [ "$name" = keys ]; then umask 077; fi
  if ! docker compose exec -T artex tar -C /app -czf - "$name" > "$out" 2>"$OUTPUT_DIR/.tar.err"; then
    rm -f "$out"
    echo "$name archive failed (is the artex service running?):" >&2
    head -5 "$OUTPUT_DIR/.tar.err" >&2
    rm -f "$OUTPUT_DIR/.tar.err"
    exit 1
  fi
  rm -f "$OUTPUT_DIR/.tar.err"
  gzip -t "$out"
  echo "wrote $out ($(du -h "$out" | cut -f1))"
}
if [ "$WITH_DATA" -eq 1 ]; then archive_dir data; fi
if [ "$WITH_KEYS" -eq 1 ]; then archive_dir keys; fi

prune() {
  ls -1t "$OUTPUT_DIR"/$1 2>/dev/null | tail -n +$((KEEP + 1)) | while IFS= read -r old; do
    echo "pruning $old"
    rm -f "$old"
  done
}
prune 'artex-db-*.sql.gz'
[ "$WITH_DATA" -eq 1 ] && prune 'artex-data-*.tar.gz'
if [ "$WITH_KEYS" -eq 1 ]; then prune 'artex-keys-*.tar.gz'; fi
echo "backup complete ($KEEP newest kept)"
