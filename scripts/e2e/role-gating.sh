#!/usr/bin/env bash
# Role-gating probe: with seeded rows, do the reviewer and operator roles see any ENABLED
# control whose action the server answers with 403? (scripts/e2e/role-gating-e2e.js)
#
#   scripts/e2e/role-gating.sh                 # everything local: initdb'd Postgres, build, run
#   ARTEX_E2E_KEEP=1 scripts/e2e/role-gating.sh   # keep the work dir (logs, screenshots, report)
#   ARTEX_E2E_HOLD=1 scripts/e2e/role-gating.sh   # bring the stack up, seed nothing, wait (poke it by hand)
#
# Everything is loopback and throwaway: a Postgres initdb'd in the work dir, a backend built
# from this tree, the Next UI, Playwright/Chromium. Exits non-zero when any enabled control
# or page load produced a 403 for a non-admin role.
#
# Needs Go, Node, initdb/pg_ctl/psql on PATH. Playwright is taken from NODE_PATH when it
# resolves there, otherwise installed into the work dir (Chromium is reused when cached).
#
# Env: ARTEX_E2E_API_PORT (29787), ARTEX_E2E_UI_PORT (26173), ARTEX_E2E_PG_PORT (57432),
# ARTEX_E2E_PROXY_PORT (29788, the recording proxy that captures the seeded traffic),
# ARTEX_E2E_UI=build|dev (build; a failed build falls back to dev), ARTEX_E2E_KEEP=1,
# ARTEX_E2E_ROLES="reviewer operator", ARTEX_E2E_ONLY=<substring of a page name>,
# ARTEX_E2E_PG_DSN=<existing EMPTY database>.
#
# Test-only settings: ARTEX_ALLOW_UNSANDBOXED=1 and ARTEX_NOTIFY_ALLOW_LOCAL=1 (so a seeded
# loopback notification channel validates). Agents are never given a reachable LLM, so no
# task actually runs. Never set these on a real instance.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
API_PORT="${ARTEX_E2E_API_PORT:-29787}"
UI_PORT="${ARTEX_E2E_UI_PORT:-26173}"
PG_PORT="${ARTEX_E2E_PG_PORT:-57432}"
PROXY_PORT="${ARTEX_E2E_PROXY_PORT:-29788}"
PASSWORD="e2e-correct-horse-battery-9"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/artex-rolegate.XXXXXX")"
mkdir -p "$WORK/shots"
PIDS=()

log() { printf '[role-gating] %s\n' "$*"; }
cleanup() {
  local code=$?
  for pid in "${PIDS[@]:-}"; do [ -n "$pid" ] && kill "$pid" 2>/dev/null || true; done
  if [ -d "$WORK/pg" ]; then pg_ctl -D "$WORK/pg" -m immediate stop >/dev/null 2>&1 || true; fi
  if [ "$code" -ne 0 ]; then
    log "failed (exit $code); last backend log lines:"
    tail -n 25 "$WORK/backend.log" 2>/dev/null || true
  fi
  if [ "${ARTEX_E2E_KEEP:-0}" = "1" ] || [ "$code" -ne 0 ]; then
    log "work dir kept: $WORK"
  else
    rm -rf "$WORK"
  fi
  exit "$code"
}
trap cleanup EXIT INT TERM

wait_for() { # url, seconds
  local i
  for i in $(seq 1 "$2"); do
    curl -fsS -o /dev/null "$1" 2>/dev/null && return 0
    sleep 1
  done
  log "timed out waiting for $1"
  return 1
}

# ---- database ----
if [ -n "${ARTEX_E2E_PG_DSN:-}" ]; then
  DSN="$ARTEX_E2E_PG_DSN"
else
  log "starting a throwaway Postgres on 127.0.0.1:$PG_PORT"
  initdb -D "$WORK/pg" -U postgres -A trust >"$WORK/initdb.log" 2>&1
  LC_ALL="${LC_ALL:-en_US.UTF-8}" pg_ctl -D "$WORK/pg" -o "-p $PG_PORT -k $WORK -c listen_addresses=127.0.0.1" \
    -l "$WORK/pg.log" -w start >/dev/null
  createdb -h 127.0.0.1 -p "$PG_PORT" -U postgres artex
  DSN="postgres://postgres@127.0.0.1:$PG_PORT/artex?sslmode=disable"
fi

# ---- backend (config, keys and data live next to the binary, in the work dir) ----
log "building the backend"
(cd "$ROOT" && go build -o "$WORK/artex" ./cmd/artex)
ARTEX_PG_DSN="$DSN" ARTEX_ALLOW_UNSANDBOXED=1 ARTEX_NOTIFY_ALLOW_LOCAL=1 \
  "$WORK/artex" -addr "127.0.0.1:$API_PORT" -proxy "127.0.0.1:$PROXY_PORT" -data "$WORK/data" >"$WORK/backend.log" 2>&1 &
PIDS+=("$!")
wait_for "http://127.0.0.1:$API_PORT/api/auth/status" 90
TOKEN=""
for _ in $(seq 1 30); do
  TOKEN="$(sed -n 's/.*Setup token for the \/setup page: \([0-9a-f]*\).*/\1/p' "$WORK/backend.log" | tail -n 1)"
  [ -n "$TOKEN" ] && break
  sleep 1
done
[ -n "$TOKEN" ] || { log "no setup token in the backend log (is the database empty?)"; exit 1; }
curl -fsS -X POST "http://127.0.0.1:$API_PORT/api/auth/init" -H 'Content-Type: application/json' \
  -d "{\"password\":\"$PASSWORD\",\"setup_token\":\"$TOKEN\"}" >/dev/null
log "backend up on :$API_PORT, admin (ARTEX) password set"

# ---- web UI: its /api rewrite points at the backend ----
export AUTOPENTEST_API="http://127.0.0.1:$API_PORT"
MODE="${ARTEX_E2E_UI:-build}"
if [ "$MODE" = "build" ]; then
  log "building the web UI (next build)"
  if ! (cd "$ROOT/web" && { [ -d node_modules ] || npm ci --no-audit --no-fund; } &&
    ./node_modules/.bin/next build >"$WORK/next-build.log" 2>&1); then
    log "next build failed (files may be mid-edit); falling back to next dev. Tail:"
    tail -n 12 "$WORK/next-build.log"
    MODE="dev"
  fi
fi
# exec, so the recorded pid is next itself and cleanup stops it.
if [ "$MODE" = "build" ]; then
  (cd "$ROOT/web" && exec ./node_modules/.bin/next start -H 127.0.0.1 -p "$UI_PORT" >"$WORK/next.log" 2>&1) &
else
  (cd "$ROOT/web" && exec ./node_modules/.bin/next dev -H 127.0.0.1 -p "$UI_PORT" >"$WORK/next.log" 2>&1) &
fi
PIDS+=("$!")
wait_for "http://127.0.0.1:$UI_PORT/login" 180
log "web UI up on :$UI_PORT ($MODE)"

# ---- Playwright ----
if ! node -e 'require("playwright")' >/dev/null 2>&1; then
  log "installing Playwright into the work dir"
  npm install --prefix "$WORK/pw" --no-audit --no-fund --silent playwright@1 >/dev/null
  export NODE_PATH="$WORK/pw/node_modules${NODE_PATH:+:$NODE_PATH}"
  (cd "$WORK/pw" && npx playwright install chromium >/dev/null)
fi

if [ "${ARTEX_E2E_HOLD:-0}" = "1" ]; then
  log "HOLD: ui http://127.0.0.1:$UI_PORT api http://127.0.0.1:$API_PORT dsn $DSN work $WORK (Ctrl-C to stop)"
  while true; do sleep 1; done
fi

log "running the probe"
ARTEX_E2E_URL="http://127.0.0.1:$UI_PORT" ARTEX_E2E_API="http://127.0.0.1:$API_PORT" ARTEX_E2E_PROXY="127.0.0.1:$PROXY_PORT" \
  ARTEX_E2E_PASSWORD="$PASSWORD" ARTEX_E2E_DSN="$DSN" ARTEX_E2E_WORK="$WORK" \
  node "$ROOT/scripts/e2e/role-gating-e2e.js"
