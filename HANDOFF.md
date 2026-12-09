# HANDOFF.md — ARTEX

**Last updated:** 2026-12-08 19:02 MST, by me: c-e8b027 fixed. Earlier hand-offs are under Deltas and in `ej handoff log`.

> Single entry point for whoever picks this up next (any agent or human), with no access to the
> originating conversation. Read this first, then the sections of the code it points at.

## Handoff policy (propagated — keep this section intact)

Any repository you work in must stay in a state where another agent (Claude, Codex, Gemini,
Antigravity, or a human) can pick up the work cold. Two things make that true, and you maintain both:

1. **`HANDOFF.md` at the repository root** — this file. It holds: what the project is and where its
   pieces live; the current state under a dated stamp; how to set up/run/test/deploy; the open work,
   each item linked to its GitHub issue; a **triage** list (lanes: agents, a human, blocked); known
   issues and gotchas; recent decisions and why; and this policy, in full, so it survives the handoff.
2. **GitHub issues for every open piece of work** — anything unfinished, deferred, newly discovered,
   or decided against for now, with enough context to act on without the originating conversation.
   Close issues when the work lands and reference them from the commit/PR. The open-work list points
   at issues; it never carries work that has no issue.

**When to update:** at the end of any session/turn that changed code, state, config, or plans, before
the final commit/push. Refresh the stamp, add/close issues, record decisions.

**Fork and merge:** keep this file in the standard form (sections below). On start, after `orient`,
`fork_handoff`; on finish, rewrite Current state and `merge_handoff` (summary, next steps, decisions,
issues opened/closed); `discard_handoff` if nothing to hand on. Without those tools:
`uv run --project ~/Documents/Projects/composite ej handoff check|init|fork|merge|discard`.

**Triage:** take the top unclaimed agents'-lane item unless given a task, and claim it. On finish,
re-rank; keep it short — the next handful, not the whole backlog.

**Propagation:** every `HANDOFF.md`/`AGENTS.md` carries this policy; `CLAUDE.md` imports `@AGENTS.md`.

## What this is

ARTEX is a self-hosted, LLM-driven **autonomous penetration-testing platform for authorized security
testing**. A planner decomposes a goal into intents; workers run real tools; results are written back
into two linked PostgreSQL graphs — an **asset graph** (*what exists*, shared across tasks) and a
per-task **exploration graph** (*what was tried, with what result and why*), joined by anchors.
Findings carry the captured request/response that prove them (recording MITM proxy + browser
extension). Every autonomous action passes through scope rules, an approval gate, and budgets.

English-translation continuation of `Autumn-27/ARTEX`, **AGPL-3.0**, hosted at `tenpointdata/ARTEX`.
Current released version: **v0.7.0** (2026-11-21); `main` is ahead with an Unreleased section.

## Where things live

See `docs/ARCHITECTURE.md` for the code-level map. Summary:

- `cmd/artex` — entry point. `agent/` — LLM roles (`goals`/`planner`/`worker`/`mainagent`/`retester`)
  + tool catalog + prompts + untrusted-output boundary. `server/` — HTTP API (~270 routes) +
  orchestration (`Manager`/`Engine`), JWT auth, SSE (~246 files). `db/` — persistence, `schema.sql` +
  numbered migrations, AES-256-GCM secret columns. `traffic/` — recording MITM proxy, replay, rewrite
  rules, tamper hooks, SOCKS5/transparent, body archive. `evidence/`, `intercept/` (approval gate),
  `guard/`, `egress/` (noise governor), `llmpool`/`llmrec`, `mcphttp`, `notify`, `report`,
  `sidequestion`, `skills/`. `web/` — Next.js 16 / React 19, embedded via `go:embed` (`-tags embedui`).
- `docs/` — `ARCHITECTURE.md`, `OPS.md`, traffic docs, `RSI.md` (self-improvement governance contract).

## Current state

**2026-12-08 — c-e8b027 fixed:** the "fresh login reported unauthenticated" flake was the `(main)` layout treating any failed `/api/auth/session` (network/proxy error) as signed out and calling logout, which revoked the valid token. The session endpoint now tells a verdict from a failed check (503), the client retries and offers Retry, and the e2e sign-in retry is replaced by a fault-injection probe. `integrations.sh` passed 5 runs in a row with no INFO line.

**2026-12-08 — c-631ee9:** `getReport` now fails the export (500 "report unavailable: the coverage ledger lookup failed, retry", logged) when `CoverageLedger` errors, matching the methodology and finding quality lookups; before, the error rendered as "coverage off" and dropped the Coverage gaps section. Coverage-off tasks still skip the lookup and get no section. No handler test injects a lookup failure (the PG fixtures share one database; none of the three report lookups has one).

**2026-12-08 — `c-d96d2b` (review):** the four record_fact refresh test failures were cross-process races, not a refresh bug. The `db`/`agent`/`server` TestMains pinged the suffixed test database before it existed, so on a fresh DSN the suite skipped its advisory lock and concurrent `go test` runs rewrote the shared `record_fact` row and flag mid-test. `db.LockTestSuite` now creates the database first and holds the lock on a pinned connection; `ensureDatabase` tolerates losing a concurrent `CREATE DATABASE`. Reproduced with three concurrent `./server` runs on fresh PG17 (all four tests failed), green after the fix.

**2026-12-08 — c-ed937d (E4 follow-up):** the Markdown report export (`GET /api/report`) has a "Methodology coverage" section (`report/methodology.go`): per applicable methodology, covered/total, then the items not covered, in-progress apart from open, capped at `reportMaxGaps`, each called untested. `getReport` fetches `MethodologyCoverage` only when the task's coverage feature is on; a failed lookup fails the report with a 500. Tests: `TestMarkdownMethodologyCoverage*` in `report/report_test.go`. The branded HTML export does not show it yet (`c-fd4abc` / E1 UI owns that surface).

**2026-12-07 — c-d059ae branch reconciled (h-fb8128).** `ej/20261124-170322-736db7` was merged with main; every change on it (E10 lane UI, findings exports, anchor-asset picker) was already on main, so its tree now equals main's (`6f8dbac`). Nothing remains to land from it; the branch can be deleted.

**2026-12-06 — c-56f7ff:** deduplicated the settled decision archive and added an archive check to the handoff size-fitting procedure.

**2026-11-30 — recovered role-gating probe.** Preserved the seeded browser probe, fixture skill and generated Next.js agent guidance from branch `ej/20261124-164959-b84825`. The earlier UI role-gating changes were already integrated on main through c-4ee114.

**2026-11-29 — c-26eeb5:** verified the existing worker traffic capture startup synchronization with five consecutive full PostgreSQL 16 server suite passes, each on a fresh database (`go test ./server -count=1 -timeout=20m`); the target test also passed explicitly. An earlier repeated-database run hit the default 10-minute package timeout after three passes as test data accumulated.

**2026-11-29 — c-8b8c4a:** removed the temporary shared agent egress floor cleanup; startup and filter-off now touch only the per-server chain. Root test verification is recorded in the handoff delta.

**2026-11-29 — c-427e0d:** the worker traffic capture test waits for the initial settings poll before caching a bundle, so startup invalidation cannot masquerade as the capture change. The test passed 20 consecutive runs on isolated PostgreSQL 16 (184.909s).

Earlier current-state entries and their links are preserved in [the current-state history](docs/handoff/2026-11-29-current-state-history.md).

## Triage (next handful)

**Agents' lane**
1. *(unclaimed)* — **`go test ./traffic` fails on main** (S), card `c-81b834`: `TestSOCKS5RemoteScope`
   gets auth reply 0x01 since #79's SOCKS5 auth; it stops `scripts/verify.sh` before the web steps. Done = cause found
   (without loosening auth), verify.sh green.
2. *(in review)* — **E9 follow-ups**: `c-4b7989` (per-exchange traffic bulk delete/export) is built on
   `ej/20261124-191203-08f678`. (`c-f729e8`, approvals triage + grouped advance + biome errors, in review on `ej/20261124-175807-17ca91`.) (`c-45c921`, the dashboard push, landed
   on main with E9 in #66.)
   "Done when" is on each card.
3. *(in review)* — **SEC: per-task uid follow-ups** (S each): `c-12df03` (single-uid start-up fails on a
   socket; MCP uid not egress-filtered), on `ej/20261124-114608-2455e2`. (`c-e70e5c` in review on
   `ej/20261124-140115-a33997`.)
4. *(in review)* — **E5: chain newest-first paging + approval row deep link** (S), card `c-601ec6`, on
   `ej/20261124-180916-b60b04`. (`c-bd9b7a` role guard + c-92bb52
   gates are in review on `ej/20261124-191154-865292`; `c-7c4715`, the client_read console, is on main.)
5. *(unclaimed)* — **SEC: upstream-gate residuals** (M), card `c-5a6f96`: task-scoped rules on proxy
   dials, go-mitmproxy keep-alive host pinning, and the global-egress-proxy bypass. Done = a test or a decision for each.
6. *(human)* — **Linux bind-mount path** (XS), cards `c-775dc2`/`c-965b0e` (landed). Done =
   `docker-compose.bind.yml` on a real Linux host starts healthy with 0755/0700 host dirs.
7. *(unclaimed)* — **E1 UI** (M), card `c-fd4abc`: show/edit classification, branding form, HTML export entry.
8. *(unclaimed)* — **E2×E5 tracker RBAC** (S), card `c-5c4009`. Done = tracker create/update/delete
   need admin (like notify channels), push/sync stay operator; RBAC tests pass.
- *(unclaimed)* — **RSI gate web UI** (M), card `c-936308`. Done = adopt/rollback from a proposals table in ≤2 clicks + password.

- *(unclaimed)* — **E7 proxy-hop TLS review fixes** (S), card `c-677166` (built and on main from
  `ej/20261124-163818-870578`): fronted-mark port-reuse race, idle timeout on the front, Accept retry
  (plan in hand-off `h-c56630`). (`ej/20261124-185428-8c1cc4`, c-ccc7a8, is reconciled with main.)

- *(unclaimed)* — **E5 UI for the gate requirement and authorization_ended pauses** (S), card `c-01377e`,
  after `c-869050`. Done = no console click hits those 409s unexplained.

**Human lane**
- **First live run through the RSI gate** (card `c-772190`, after `c-f1518c`): propose → held-out
  suite → evidence → adopt (password) → rollback on the bench instance with `ARTEX_RSI_LOOP=on`.
- **E8 first live held-out run** (card `c-f1518c`): needs a bench instance, an LLM, a judge key and a
  drost-benchmarks checkout. Done = a `report.md` with per-gate passes/n for baseline vs builtin.
- Revisit tracking: E1–E10 are on the private Composite board (decided 2026-11-23, repo is public).
  File GitHub issues only if the repo goes private or you want them public.
- Decide engagement-governance direction (E5): how formal the rules-of-engagement/authorization
  artifact should be for your use.
- **SEC: live Playwright scope-relay check** (XS now), card `c-517c2d`: put an LLM key in `bench/.env`
  and run `scripts/live-scope-check/run.sh` (it builds nothing: `docker build -t artex:verify .` first).
  Done = the script prints `RESULT PASS`: in-scope exchanges recorded, `excluded.verify.test` refused
  with no exchange. Needs only the key: the targets are local nginx containers the script starts.
- E5 shipped a lightweight artifact (reference, signatory, scope, window, technique classes); the gate
  is now forced on for tasks with one (c-f4115c). Decide whether the extra admin-only routes in `server/rbac_policy.go` (tools, MCP, agents, LLM config,
  notify) suit how operators work.
- **SEC: approve filing the go-mitmproxy keep-alive host-pinning bug upstream** (XS), card `c-9b48b7`.
  Draft issue + tested patch: `docs/upstream/go-mitmproxy-keepalive-host-pinning.md`. Done = issue and PR
  open at lqqyt2423/go-mitmproxy (an agent can file once approved).

- **E7 on a real multi-machine cluster with a real model** (card `c-620510`): separate hosts, a real CNI
  with `networkPolicy.enabled`, an LLM key and an Ingress with TLS. Follow `deploy/lab/README.md` "Real cluster";
  `scripts/k8s-install-checks.sh` prints the table to paste into docs/DISTRIBUTED.md.

**Blocked**
- *(none)* — `c-1198a2` (E2 e2e in CI) landed as the `web-e2e` job; its first green PR run is still to be seen.

## Set up / run / test / deploy

- **Toolchain:** Go (see `go.mod`), Node (web), Docker + Compose, PostgreSQL. Verified present
  locally: Go 1.27.1, Docker 29.4, Compose v5.1, Node v24.14.
- **Build backend:** `go build ./...` (verified: exit 0).
- **Web deps:** `cd web && npm ci`, then `npx tsc --noEmit` and `npm run lint` (both must be clean; CI gates on them). **Embedded-UI build:** `./build.sh`.
- **Run (Docker):** `cp .env.example .env` (set `POSTGRES_PASSWORD`), `docker compose up -d --build`,
  open http://localhost:8787, setup token via `docker compose logs artex | grep "Setup token"`.
- **Verify (reproduces CI):** `scripts/verify.sh` (fast set, no Docker); `--full` adds `go test -race`
  + web static build; `--security` runs `govulncheck ./...`.
- **Browser e2e (E2 integrations):** `scripts/e2e/integrations.sh`. It needs Go, Node, and initdb/pg_ctl,
  or `ARTEX_E2E_PG_DSN` set to an empty database. It installs Playwright unless it resolves on `NODE_PATH`
  (CI: `npm ci` in `docker/playwright`, `NODE_PATH=docker/playwright/node_modules`; job `web-e2e`).
  `ARTEX_E2E_KEEP=1` keeps the logs and screenshots. Ports are set with `ARTEX_E2E_{API,UI,PG}_PORT`.
- **Role probe (RBAC in the UI):** `scripts/e2e/role-probe.sh` (about 5 minutes, same harness).
  `ARTEX_E2E_ROLES=reviewer` and `ARTEX_E2E_PAGES=/system` narrow a run. With `ARTEX_E2E_KEEP=1`, per-role
  JSON reports and screenshots land in the work dir's `shots/`. Use free ports when another dev backend
  holds 28787/28788.
- **Benchmark harness:** `scripts/benchmark` against the subject instance `docker-compose.bench.yml`
  (`cp bench/.env.example bench/.env`, set `ARTEX_PG_PASSWORD` + an LLM key, then
  `docker compose -f docker-compose.bench.yml up --build -d`; `ARTEX_BENCH_PORT=18787` when a production
  instance holds 8787). Builds from the production `Dockerfile`, own Postgres and named volumes,
  `ARTEX_RSI_LESSONS=off`. Details in `scripts/benchmark/README.md` ("Subject instance").
- **Container egress/login check:** after `docker compose up`, run
  `scripts/docker-egress-probe.sh <artex container> [host port] [LAN url]`, then set the admin
  password and run `scripts/docker-login-probe.js` inside the container (usage in its header).
  On Docker Desktop, use named volumes for data/keys/skills (card `c-775dc2`); a separate
  `docker compose -p <name>` project with its own ports keeps a verification stack apart from a
  running one.

## Open work

Expansion items E1–E10 from the plan (see Decisions for the full document). Tracked privately on the
Composite ARTEX board, not as GitHub issues, because the repo is public (decision 2026-11-23).
Card ids in brackets:

- **E1** [`c-8f9cca`] Client-grade reporting & deliverables (scoring, remediation, framework mappings, branded export).
- **E2** [`c-6def05`] Backend, UI (`c-597eb6`) and UI follow-ups (`c-2d91eb`) are done, on main (see Current state). Follow-ups:
  [`c-119206`]/[`c-81193b`] role-gate the E2 UI controls and finding detail (landed); [`c-1198a2`] e2e in CI (job `web-e2e`, awaiting its first PR run);
  [`c-da9198`] scheduled sync plus a per-tracker lock (on main via #80; UI `c-224317` landed); [`c-c2bdc8`] signed webhooks (on main via #80); [`c-ea60a0`] one parser
  per format, import links 0034 (in review).
- **E3** [`c-d25ff9`] — gate built (in review). Follow-ups: hardening `c-0d277f` (in review), UI `c-936308`, first live run `c-772190`, proposer/critic `c-c89f5b` (on main; follow-ups `c-4bbf29` live run, `c-0aaa24` model drafter in review).
- **E4** [`c-c0bb07`] Methodology-driven coverage: landed 2026-11-24 (see Current state). Follow-ups:
  [`c-ca2bd0`] an operator-chosen methodology per task (landed; "none" + PATCH `c-aed5fd`, in review); [`c-ed937d`] checklist completion in the Markdown report export (landed 2026-12-08).
- **E5** [`c-669406`] Engagement governance. The backend is done, on main. Follow-ups:
  `c-5b5421` (client binding), `c-869050` (UI, in review), `c-f4115c` (lifecycle gaps, in review; follow-up `c-01377e`), `c-92bb52`
  (role-aware controls on existing pages), `c-7c4715` (client_read console, on main), `c-601ec6` (chain paging + row deep link, in review).
- **SEC** [`c-f89815`] Gate-off custom http tool dial checks: in review (see Current state).
- **TEST** [`c-d96d2b`] record_fact refresh tests fail on main with Postgres: fixed (suite lock on a fresh test database), in review.
- **E6** [`c-cb0093`] Cost/observability dashboard + OpenTelemetry export — landing; browser check [`c-4c8fd6`], cost RBAC [`c-9ca57a`].
  `c-9ca57a` status: client_read binding and `/api/llm/cost` are on main, and the sidebar's `need`
  (default read) already hides Cost from client_read. Left: port the explicit `/api/llm/cost` and
  `/api/tokens` read rules in `server/rbac_policy.go` and `TestSpendRoutesRefuseClientRead`
  (`server/llm_cost_rbac_test.go`) from branch `ej/c-9ca57a-llm-cost-rbac` (commit `7d6b4cf`). Its web
  half (`requires`, `lib/permissions.ts`) is superseded by main's `need` and should not be ported.
- **E7** [`c-d60149`] Distributed/remote workers (queue-backed intents) for larger engagements; Helm chart.
  Follow-ups: `c-3b781a` and `c-548e8b` (TLS to the control API) in review; `c-677166` (TLS on the
  proxy hop; on main, review fixes open), `c-29ff19`, `c-43dbfc`, `c-1e3b53`, `c-1bbeb6`, `c-18f7a8`; `c-8cfbfe` (kind install recorded, in review; `c-7ad4da` closed by it).
  From the install: `c-6bcdd3` (other state workers read only at start), `c-d4946f` (egress deny re-resolved;
  in review), `c-597b06` (stale node rows; in review), `c-620510` (real multi-machine cluster, human).
- **E8** [`c-5487e8`] Planner/worker evaluation suite (regression targets, prompt-version A/B via the benchmark gate).
- **E9** [`c-73af97`] Frontend/UX pass (tables over cards, fewer-clicks triage workflow, live engagement dashboard).
- [`c-517c2d`] Live Playwright task check of the scope relay: harness ready (`scripts/live-scope-check/run.sh`); needs only an LLM key.
- [`c-3b9252`] Capture-proxy upstream connection reuse across scopes (rules checked only at dial time).
- [`c-9b48b7`] go-mitmproxy keep-alive host pinning: report and patch drafted and tested (`docs/upstream/go-mitmproxy-keepalive-host-pinning.md`), **not filed: waiting on Ian's go-ahead**. Still unfixed through v1.9.5; then bump and drop `unpinHostChange`.
- [`c-dadc14`] Verify the security branch on Linux root, in Docker and against Postgres, plus the web typecheck.
- [`c-775dc2`/`c-965b0e`] In review (landed): only the Linux bind-mount path on a real Linux host is unverified.
- [`c-8d54d5`] Capture proxy: insecure upstream only for in-scope targets — in review; Docker build unchecked.
- [`c-bd9a6d`] Residual gaps from the High/Medium fixes — in review (constraint provenance, no-follow file manager, web token cleanup).
- [`c-12df03`] Single-uid start-up fails on a socket in a run dir; MCP uid is not egress-filtered — fixed, in review.
- [`c-cc25b6`] Low-severity audit items — merged; remaining: Docker build of the new `Dockerfile`, `verify.sh --full`, browser check of CSP/Host guard.
- [`c-d689e2`] First GitHub run of the c-cc25b6 SHA-pinned workflows — **blocked until main is pushed** (the pinned workflows reach main with the c-cc25b6 merge, 2026-11-29).
  Pre-checked offline 2026-11-24: all 15 pinned SHAs resolve to their tagged commits (gh api). Before the
  `release.yml` workflow_dispatch dry run, gate `actions/attest-build-provenance` on
  `github.event_name == 'push'`: the repo is public, so a dry run would otherwise write a repo attestation
  and a public Sigstore log entry. Dependabot `github-actions` PRs start only once the new `dependabot.yml`
  is on main (origin/main's has no `github-actions` entry).
- **E8 follow-ups** [`c-f1518c`] first live run, [`c-75c593`] bench
  image from a clean clone, [`c-d73308`] per-profile sampling pin (landed, #69; live check rides on `c-f1518c`).
- **DB** [`c-c18f43`] Migration collisions: main renumbered the pending branches (0026–0032); the check (`scripts/check-migration-versions.sh`, CI `migration-versions`) keeps new ones above main's newest. Card can close once this branch is on main.
- **E10** [`c-72dd9d`] Code-security lane: built 2026-11-24, in review (see Current state). Follow-ups:
  [`c-d059ae`] lane in UI and exports (on main; its branch equals main);
  [`c-7651e5`] stat cards + fact-node link (built, in review); [`c-c978e3`] SAST-guided runtime verification;
  [`c-5c4009`] tracker RBAC (E2×E5).

- [`c-cea6ac`] Explain how a c-4c8fd6 task reached `done` while its bootstrap decomposition still ran (spike).
- [`c-7e0087`] Agent egress floor, one chain per server: on main (with `c-02e554`, `c-b73542`); `c-8b8c4a` (removing the legacy shared-chain cleanup) is done.

## Known issues and gotchas
- go-mitmproxy is vendored and patched in `third_party/go-mitmproxy` (per-host upstream TLS, `c-8d54d5`); upgrade and limits: `docs/handoff/2026-11-24-capture-proxy-upstream-tls.md`.
- **Bumping bbot fails the image build** until `docker/bbot-tools.lock` and the deps_pip list in
  `docker/bbot-requirements.in` match it (see `docs/handoff/2026-11-24-bbot-tool-pins.md`).
- **Only a verdict signs a user out** (c-e8b027): `GET /api/auth/session` answers 200 `{"authenticated":…}` for a
  verdict and 503 when the user lookup fails; the web client (`checkSession` in `web/src/lib/auth.ts`) retries a check
  without a verdict and the `(main)` layout shows Retry rather than calling logout, because logout revokes the token.
  Keep that distinction in any new auth gate. `roles-e2e.js` `probeSessionCheckFailure` guards it.
- Ticket push/sync of one tracker refuses with 409 while another holds `ticket_sync:<id>`; callers retry rather than wait. The sync cursor is per process (in memory), so a restart or a second instance starts a new pass (an extra visit per link, never a skipped one).
- **PG-backed Go tests on a Mac with a throwaway cluster:** `ARTEX_PG_DSN` must be a `postgres://` URL
  (a key=value DSN makes every PG test skip silently), and Homebrew `postgres` aborts at start
  ("postmaster became multithreaded") unless `LC_ALL` is set. Recipe: `export LC_ALL=en_US.UTF-8;
  initdb -D /tmp/pg/d -U artex -A trust; pg_ctl -D /tmp/pg/d -o "-p 55439 -k /tmp/pg" start;
  ARTEX_PG_DSN=postgres://artex@localhost:55439/artex?sslmode=disable go test ./db ./server` (or
  `scripts/verify.sh` with that env). Under trust auth `TestConnectWithoutPasswordRealPG` skips, and
  `TestManagerSOCKS5UDP…` skips unless 127.0.0.2 is aliased (`sudo ifconfig lo0 alias 127.0.0.2 up`).
  Each package shares one `<db>_<pkg>` database across its tests, so a test must not assume fresh
  ID sequences (c-7816d0).

- **bbot as the executor:** call `bbot` from PATH, not `/opt/bbot/bin/bbot` (only the wrapper seeds the home).
  `retirejs` and `dnsbrute` download their repository/wordlist at setup, so they hard-fail (and abort the scan)
  without egress to GitHub.
- **Compose overlay's plain proxy is on `0.0.0.0:8788`** (see `docs/handoff/2026-11-24-e7-tls-hop-compose.md`).
- **`scripts/*.sh` must run on macOS's stock bash 3.2**: no `mapfile`/`readarray`, `declare -A`,
  or `${x,,}`. A bash-4 builtin fails with "command not found" and the step silently passes (the gofmt
  check was skipped on every Mac run until c-c81e74 replaced `mapfile` with a read loop).
- **bbot `portscan` (masscan) cannot run as the executor**: it needs raw sockets and fails setup with
  `No such file or directory: 'sudo'`. This is by design (see Decisions, c-18c9c6); use `nmap -sT`.
- **`next dev` writes `web/AGENTS.md`** (Next 16 agent rules) on start. Delete it before committing; it
  is not this repo's file.
- **SSE in dev goes through the Next rewrite** (`/api/*` → `AUTOPENTEST_API`, default :8787). Keep
  `compress: false` in the dev branch of `web/next.config.mjs` and the `: open` comment in `openSSE`, or
  streams buffer or stay unopened in the browser.

- **Migrations must be numbered above main's newest** (c-c18f43): run `scripts/check-migration-versions.sh` (also in verify.sh and CI); `db/migrate_test.go` derives its list from the files. Detail: `docs/handoff/2026-11-24-migration-versions.md`.
- **E2's migration is 0015 (on main); E10's lane columns are 0024.** The E10 branch
  (`ej/20261124-150533-1ba29e`) had renumbered E2 to `0023_integrations.sql`, but E2 landed on main as
  0015 and main's 0023 is `0023_distributed_workers.sql`, so c-d059ae's branch dropped the renumber. Both are
  on main now; never land the old E10 branch on its own. A dev database that applied
  E10's `0023_integrations` refuses to start: `DELETE FROM schema_migrations WHERE version IN (23,24)`
  (0015 and 0024 are idempotent) or drop it. Server tests use per-package databases (`artex_server`, `artex_db`, …).
- **PG test suites serialize per database through `db.LockTestSuite`** (advisory lock 7337741002, taken in
  TestMain after `SuffixTestDatabase`). Advisory locks are per database, so the database must exist before the
  lock: a new package TestMain should call `db.LockTestSuite`, not ping-then-lock (that skipped the lock on a
  fresh DSN and let concurrent runs race, c-d96d2b).
- **E1's migration is 0029** (`ej/20261124-083744-02fa3c`); older notes saying "E1 holds 0017" are stale.
- The RSI gate trusts the judge verdicts in uploaded arm records (it checks the registered run and arm
  ledger, not the grading); the owner reads `report.md` before adopting. The generic
  prompt editor stays an owner path outside the gate and is what the bench harness uses to switch arms.

- go-mitmproxy (v1.9.2 through v1.9.5) pins a keep-alive plain-HTTP client connection to the first host's upstream; `unpinHostChange` (`traffic/scope.go`) works around it until an upstream fix ships (`c-9b48b7`). Bumping to v1.9.5 alone does not fix it.
- go-mitmproxy v1.9.2 has no upstream dial hook. Every capture-proxy upstream dial goes through its
  upstream-proxy URL, which is our loopback gate (random credential, `traffic/upstream_gate.go`). Do not
  set `SetUpstreamProxy` back to returning nil: nil means a bare `net.Dialer` as root, with no checks (`c-485de0`).
- A task's proxy scope rides on the proxy URL userinfo (`egress/proxycred.go`). Code that rewrites a
  proxy URL must keep it (`MarkProxyURL` does); prompts and logs show it stripped
  (`egress.WithoutProxyCredential`). The client-connection binding is keyed by remote address, the only
  key go-mitmproxy hands `upstreamFor` (`traffic/scope.go`). A client that cannot send a credential
  (Chromium's `--proxy-server`) gets a scope relay instead (`traffic/scope_relay.go`): the binding is
  the relay's outbound address, stored before any byte is forwarded, and it wins over a credential.
- The scope is checked when the proxy dials upstream, not per request. So `ForgetScope` also closes
  every proxy client connection bound to the token, by credential (`sink.scoped`) or by relay
  (`sink.relayed`), through `sink.clients` (`traffic/scope.go` `closeScope`). That closes the
  connection's open upstream too. A path that forgets a token without `ForgetScope` would bring back the
  pinned-upstream reuse. Test: `traffic/scope_forget_test.go`.
- **Gate off still resolves names** the platform dials (WebFetch, custom http tool, redirects): the
  egress floor in `intercept/target_egress.go` applies block rules and the metadata deny to addresses.
  It writes no target rows and asks for nothing.

- **Guardrails are invariants.** Scope/target gate, interception gate, budgets, noise governor,
  untrusted-output boundary, audit trail — never weaken/bypass/route around them. `RSI.md`
  "immutable surfaces" must never enter an automated search space.
- **govulncheck depends on the toolchain.** Run it with the pinned toolchain
  (`GOTOOLCHAIN=go1.26.11 go run golang.org/x/vuln/cmd/govulncheck@latest ./...`). A newer local Go
  that is behind on patches (e.g. go1.27.1) reports standard-library vulns that do not affect the
  shipped build (Dockerfile and CI pin 1.26.11).
- **Migrations fix forward** — a published `db/migrations/*.sql` is never edited.
- **Audit chain is append-only:** `UPDATE`, `DELETE` and `TRUNCATE` on `audit_chain` fail, and artifact
  rows reject `UPDATE`. A test database that gets polluted has to be recreated, not cleaned. Verify only
  catches a full consistent rewrite by a DB superuser if `head_hash` is compared with a copy kept
  outside the database.
- **Embedded UI** requires `-tags embedui`; a plain `go build` omits the web assets.
- **Root tests on Linux:** run them as root in a container, e.g. `docker run --rm --cap-add NET_ADMIN
  -v "$PWD":/src -w /src -e ARTEX_PG_DSN=postgres://… golang:1.26.11-bookworm go test ./...`. Without
  root, the `*AsRoot` tests skip; without `ARTEX_PG_DSN`, the PG-backed tests skip (macOS runs miss both).
- **Egress floor test:** `TestAgentEgressFloorRefusesMetadataAsRoot` needs root, NET_ADMIN, iptables,
  iproute2 and curl (`apt-get install -y iptables iproute2` in `golang:1.26.11-bookworm`); it skips without
  them. The floor's rules show up in `iptables -S ARTEX_AGENT_FLOOR_<exec uid>`; its jumps in `iptables -S OUTPUT`
  (comment `artex-floor-<exec uid>`). Servers sharing a network namespace need different `-exec-uid`s. It needs `iptables-restore` (in the `iptables` package).
- **Egress probes:** as the executor, `/app/artex __artex-exec-drop 10001 10001 -- curl …`; rule hits
  show up in `iptables -L ARTEX_EGRESS -v -n -x`.
- **Never bind-mount `/app/data`, `/app/keys` or `/app/skills` on Docker Desktop** (macOS/Windows/WSL):
  the isolation self-test fails closed (exit 78). Use the named volumes; `docker-compose.bind.yml` is Linux-only.
  Do not "fix" it with `-dev-insecure-no-isolation`, which hands agents the JWT and secret keys.
- **egress.sh MCP uid:** main's rule is the one in force (it fails closed on a bad `ARTEX_EXEC_MCP_UID`);
  the looser rule from `c-bd9a6d` (`5be8c4b`) was dropped when that branch merged with main.
- **Postgres tests on macOS:** a throwaway cluster works (`brew install postgresql@17`, `initdb`,
  start `pg_ctl` with `LC_ALL=en_US.UTF-8` or the postmaster aborts as "multithreaded"). Use password
  auth, not `trust`: `TestConnectWithoutPasswordRealPG` expects a passwordless connect to be refused.
  The SOCKS5 UDP datagram test needs `sudo ifconfig lo0 alias 127.0.0.2 up`, else it skips.
- **With the gate off, names are still resolved** for tools the platform connects to (always-on
  egress checks, `intercept/target_egress.go`); a test counting resolver lookups must expect them.
- **Secrets** are AES-256-GCM sealed with per-column AAD; losing the key (`keys/secret.key` or
  `ARTEX_SECRET_KEY`) loses stored secrets.

## Decisions

- **2026-12-08** — c-e8b027: a session check that gets no verdict never signs the user out. The cause was not a server
  rejection branch: the code passed 40/40 stress sign-ins on both the Nov 29 tree (`ea51aa929`) and main. One injected
  failed check reproduced every reported symptom, because the client's logout revoked the token (`revoked.has`).
  `/api/auth/session` now answers 503 on a user lookup error. An unreadable password version stays a plain "no",
  since only a login repairs that state. Every other caller still fails closed.

- **2026-12-08** — c-ed937d: a failed methodology coverage lookup fails the report export (500, retry), as the
  finding quality lookup does. Rendered as an empty list it would read as "no methodology applies" and drop
  the untested items. c-631ee9 extended this to the coverage ledger lookup:
  a nil ledger is how the report says "coverage off", so a failed `CoverageLedger` now fails the report too.

- **2026-11-29** — `c-a0af33` (logout revocation) is closed by main's per-token revocation
  (`server/auth_revoke.go`, from c-cc25b6). Branch `ej/20261123-192346-aa7ae3` had a per-account
  epoch version that signed every session out at once. At merge its code was dropped in favour of
  main's narrower design; only its correction of the `web/src/lib/auth.ts` logout comment was kept.

- **2026-11-24** — `c-8d54d5`: patched vendored go-mitmproxy for per-host upstream TLS trust; reasons in `docs/handoff/2026-11-24-capture-proxy-upstream-tls.md`.
- **2026-11-24** — E5 lifecycle (c-f4115c): an artifact forces the gate; expiry/revocation pauses; password self-service reuses `/api/auth/change-password`. Why: `docs/handoff/2026-11-24-e5-artifact-lifecycle.md`.
- **2026-11-24/29** — c-3b9252 (capture-proxy upstream reuse across scopes): closed by a test and a
  decision. go-mitmproxy v1.9.2 dials one upstream connection per client connection
  (`ConnContext.ServerConn` via `getUpstreamConn`, through the gate); its only cross-client pool is the
  attacker's separate client (`http.Transport`), which ARTEX uses only for plain-HTTP requests that
  `unpinHostChange` (`traffic/scope.go`) reroutes. That pool keys idle connections by the upstream URL,
  and since c-5a6f96 (#22) `upstreamFor` puts the client's scope token in that URL's user, so two scopes
  never share a pooled connection; the gate also reads each relayed request's scope from its own
  Proxy-Authorization. `TestUpstreamConnectionsNotSharedAcrossClients` pins one upstream per client
  connection (mutation-checked: forcing `UseSeparateClient` on every request fails it).
- **2026-11-23/24** — c-775dc2 named volumes by default; c-965b0e idle hold + unhealthy healthcheck on an isolation refusal: see `docs/decisions.md`.
- **2026-11-24** — c-5018f6: a wrong current password on `POST /api/auth/change-password` answers
  **403**, not 401 (`server/auth.go` `authChangePassword`), matching `authInit`. `web/src/lib/api.ts`
  `http()` reads every 401 as an expired session and redirects to `/login`, so a 401 signed the user
  out over a typo. The server side was changed rather than exempting the route in `http()`, so a really
  expired session still redirects from every route. The c-f4115c console-user path answers 403 too.
- **2026-11-24/29** — c-834a5a: biome errors were fixed in code, not by relaxing `biome.json` (empty catches
  carry a comment, fire-and-forget calls are `void`, labels use `htmlFor`/`id`, clickable rows are
  keyboard-operable; `biome-ignore` only with a stated reason). Most of the original 84 were also fixed by
  main's E9 pass (c-73af97); the merge kept main's files and fixed the one remaining error (integrations
  `sync-interval.tsx` label). `npm run lint` gates CI and `verify.sh`; warnings/infos stay below the gate.
- **2026-11-24** — c-9ca57a: the global spend routes (`/api/llm/cost`, `/api/tokens/*`) refuse client_read
  (403) rather than filtering by company, and stay at `read` rather than admin-only. The `llm_usage` rows
  are not company-scoped and the other roles are global by design, so a company filter would be a new
  scoping model, and admin-only would hide spend from the operators running engagements.
- **2026-11-24** — c-1229ff: bbot's home is seeded by a PATH wrapper running as the caller, not by root in
  `execHomeFor` (root writing into an executor-owned home invites symlink races).

- **2026-11-24 c-83ae7b:** a profile cap > 0 wins either way; only 0 maps to the role default. One 16384 default
  for these roles (largest observed reply 5,823; truncation resume still completes longer ones). Applied in each
  role's `maxTokens()` in `agent/`, so the chat and future callers get it with no server wiring.

- **2026-11-24 — migration versions are checked, not reserved** (c-c18f43): see `docs/handoff/2026-11-24-migration-versions.md`.
- **2026-11-24 c-7651e5 (stat cards / graph deep link):** the findings stat cards apply only the
  page-wide filters (company, `import_id`, `lane`), not the per-view ones (severity, status, ...), so
  the cards keep showing the breakdown the dropdowns pick from. Under `import_id`/`lane` archived (cold)
  task aggregates are left out, as under company: they carry no import or lane attribution. The task
  detail tab is URL state (`?tab=`); `?node=` implies the graph tab, opens the node's drawer and centers
  on it once (a later poll does not reopen a drawer the user closed); a node folded into a digest opens
  its drawer without centering.
- **2026-11-24** — c-ccc7a8: `connSet` (c-677166) is the one relay helper, not `relayConns` (c-6bcdd3), because it
  already served three relays including the TLS front, whose accept listener (a `tls.NewListener`) differs from the
  raw one. It gained relayConns' listener ownership and once-close, so no relay carries its own `ln`/`once`. The
  splice now closes a destination that cannot half-close (CredentialRelay's old `pipeTunnel` behaviour) instead of
  leaving the other direction waiting; TCP and TLS conns both half-close, so the existing relays are unchanged.
- **2026-11-24** — c-20c400: the one worker settings follower compares the agent-baked settings **by value every
  poll**, not by `agent_settings_revision` (removed). The revision bump in `putSettings` was best-effort (a failure
  only logged), and a lost bump left a worker's agents on the old egress path, past the recording proxy and its
  scope. Any direct write (c-7ad4da's test flips `SetTrafficEnabled` with no bump) was missed too. Comparing the
  values costs 8 single-row reads per poll per worker (syncSharedEgress already read 5). The LLM config keeps its
  revision because the profiles are many rows. An `applyLLM` failure after a change does not block claims: task
  agents are built per task from the Manager's already-updated settings, so dropping them fixes the egress path.
- c-7e0087 (per-server egress floor chains), E10, E2 and c-2d91eb decisions: `docs/decisions.md`.
- Older decisions (E2–E10, E7 c-d60149…c-20c400, security, bench) moved to `docs/decisions.md` (c-ccc7a8).
- Further older decisions (security fixes, capture-proxy scope, per-task uids, E5, E8, client binding and others) are in
  `docs/handoff/decisions-archive-2026-11-24.md`.
- **2026-11-24 c-3d7433:** "never decomposed" vs "goalless by design" is read from the activity log, no migration: a
  finished decomposition always writes a goal and `Run` then logs `Planning round N`, so zero goals plus no round but
  round 0 means it was lost. Only miss: every goal deleted before round 1 (re-decomposed, harmless). Paused tasks are
  not bootstrapped at restore (it would un-pause them); resume derives it.

- **2026-11-26** — DVGA ground truth v3 records that a failed upload still creates a private paste and audit entry, and that GraphiQL trace disclosure applies to GraphQLError instances. DoS remains excluded.

- **2026-11-24** — c-677166: the proxy hop's TLS runs between two relays, because agent tools cannot use a
  TLS proxy. Helm checks the front's certificate against `<release>-control`
  (`ARTEX_CONTROL_PROXY_TLS_NAME`) rather than adding a name, which a kept `generate` certificate would lack.

- **2026-11-24** — c-517c2d: the live check uses targets we start ourselves (nginx on the verify
  project's network) instead of a public or third-party bench target, so authorization is never in
  question and the result needs only an LLM key. The excluded host is embedded as an `<img>`, so the
  browser dials it on load even when the model doesn't follow the link.
- **2026-11-24 c-cce755 (RSI action roles):** `POST /api/rsi/proposals/{id}/rollback` needs `admin`
  (one exact rule in `server/rbac_policy.go`): it re-points an agent's live prompt version, the same effect as
  `PUT /api/agents/...`. No password, so the owner (admin) keeps one-step rollback. Reject, propose and evidence stay
  `operate` (the default): reject applies only before adoption and changes no live prompt, and the proposer and bench
  harness post with operator tokens; adopt stays `operate` + owner password. Not a blanket `/api/rsi` mutate rule,
  which would lock the proposer out. Reverses the earlier "reject and rollback need only a session" line in `RSI.md`.
  The RSI page (c-936308, unmerged branch `ej/20261124-192153-48c72c`) must gate the Rollback button on
  `useCan("admin")` and keep reject on `useCan("operate")` (follow-up c-a842a0).
- **2026-11-24 c-c2bdc8 (tracker webhooks):** a delivery is a hint, never state: it names a ticket and the
  normal sync reads the tracker API, so forged or replayed payloads cannot set a finding status. Jira is
  supported only through Jira Cloud's HMAC-signed admin webhooks (`X-Hub-Signature`); a secret in the URL was
  rejected (it lands in proxy/access logs) and Connect JWT is out of scope. The webhook secret is not an
  outbound credential, so a destination change keeps it. Every refusal is the same 401 so tracker ids are not
  probeable.

- **2026-11-24 c-f729e8 (approvals triage):** approval keys are A/D (separate verdict set from findings' C/F/D/A/I/P;
  the meaning of a key depends on the queue). They act only on an open pending request, never on a selection or with
  nothing open; batch decide keeps its confirmation dialog. The grouped view advances within the same group across
  pages, not into the next group. biome `useNullishCoalescing` hits were silenced with reasoned ignores, not `??`,
  where `||` deliberately treats "" as missing (display fallbacks).

- **2026-11-24** — c-8cfbfe / c-d4946f (cluster egress deny in `egress.sh`, re-resolved, atomic rebuild) and the socket-LB CNI gotcha: `docs/handoff/2026-11-24-e7-kind-install-egress.md`.
- More 2026-11-24 decisions (c-45c921, c-18c9c6, c-548e8b, c-3b781a, E10, E2, c-2d91eb, c-13e86c, c-ca2bd0, c-7c4715) moved to `docs/decisions.md`.
- Older 2026-11-24 decisions (c-869050, E2 UI c-597eb6, E2, agent-written constraints, opt-in proxy auth): `docs/handoff/2026-11-24-decisions-archive.md`.

- **2026-11-24** — `TestGateOffTaskIsUnchanged` ("3 lookups", `c-3157b4`) was a stale test, not a gate
  regression: the lookups are the always-on egress floor from `d9964fc`, so the test changed, not the
  check. Detail and local Postgres test setup: `docs/handoff/2026-11-24-gate-off-test.md`.

## Deltas

<!-- composite:deltas · newest first; Composite rewrites this block on every merge (ej handoff merge / merge_handoff) -->
- **2026-12-08 19:02 MST** · me · `ej/20261129-150333-ef65ad` `2430ad0`→`db6ab93` (50 commits) · `h-18e3cd` — c-e8b027 fixed. Root cause: the (main) layout treated any failed GET /api/auth/session (network/proxy error, bad body) as signed out and called logout, which revokes the valid token server-side. One injected failed check reproduced every reported symptom. The server code did not reject on its own: both the Nov 29 tree ea51aa929 and main passed 40/40 stress sign-ins. Server: checkSession is three-valued, and /api/auth/session answers 503 on a user lookup error plus Cache-Control: no-store. Web: checkSession retries a check without a verdict and returns unreachable, and the layout shows Retry instead of logging out. e2e: the sign-in retry is removed and a fault-injection probe (probeSessionCheckFailure) is added. Verified: Go tests (incl. PG), verify.sh, integrations.sh 5/5 with no INFO, and the probe fails on the old web code. **Next:** Optional follow-up: requireAuth still answers 401 on a user lookup error, so the client's http() redirects to /login (no revocation, fails closed). Answering 503 there would avoid a needless bounce during a DB blip. **Decided:** Only a server verdict signs a user out; a check with no verdict retries and then offers Retry, because logout revokes the token. An unreadable password version stays a plain "no" (not 503), since only a login repairs that state. Every yes/no caller of the session check still fails closed.
- **2026-12-08 18:34 MST** · claude-code (after codex-mcp-client) · `ej/20261129-162220-c738f5` `af448d0`→`a40281d` (30 commits) · `h-f361c1` — c-d96d2b root cause found and fixed: the db/agent/server TestMains pinged the suffixed test database (<name>_server…) before it existed, so on a fresh DSN the suite skipped its per-database advisory lock and concurrent go test processes raced on the shared record_fact row and refresh flag. Reproduced (3 concurrent ./server runs on fresh PG17 → all four tests fail with the reported messages); added db.LockTestSuite (create DB, then lock on a pinned connection) used by the three TestMains, and ensureDatabase now tolerates losing a concurrent CREATE DATABASE (42P04/23505). Regression tests in db/testsuite_test.go. Verified: concurrent repro green; full db, agent, evidence, server suites pass on fresh PG17 (server 974s). **Next:** Review and land the branch. No record_fact refresh code change was needed. Optional: move evidence/testmain_test.go to db.LockTestSuite too (it already creates the DB via db.Open, so it is not affected). **Decided:** Fixed the test harness, not the refresh: the refresh code is correct and passes alone; the failures needed a second process mutating the same database. The lock helper lives in package db next to SuffixTestDatabase so every package TestMain shares one implementation. The full-suite run was on the pre-merge tree; main's merge touched only egress-floor and docs files.
- **2026-12-08 18:21 MST** · claude-code · `ej/20261208-181236-381184` `2744a9b`→`66928da` (1 commit) · `h-7f129d` — c-ed937d (E4 follow-up): the Markdown report export (GET /api/report) now has a "Methodology coverage" section (report/methodology.go). For each methodology that applies, it shows covered/total and then the items not covered: in-progress items first, then open ones, at most reportMaxGaps per methodology, each marked untested. getReport fetches MethodologyCoverage when the task's coverage feature is on. A failed lookup fails the report with a 500. Tests TestMarkdownMethodologyCoverage and TestMarkdownMethodologyCoverageCap cover a WSTG-scored task, a task with no methodology and the cap. scripts/verify.sh passed. **Next:** c-631ee9: make getReport fail on a CoverageLedger lookup error (it currently renders as coverage off). The branded HTML export does not show methodology coverage yet; that belongs with E1 UI (c-fd4abc) if wanted. **Decided:** A failed methodology coverage lookup fails the report (500, retry), as the finding quality lookup does, and is not rendered in the report. Shown as an empty list, it would read as "no methodology applies" and drop the untested items. **Issues:** opened #c-631ee9; closed #c-ed937d.
- **2026-12-07 15:01 MST** · claude-code (after codex-mcp-client) · `ej/20261124-170322-736db7` `6d11aff`→`32c4f3d` (50 commits) · `h-fb8128` — Finished the interrupted merge of main into ej/20261124-170322-736db7 (c-d059ae, E10 lane UI/exports). Every change on the branch was already on main, which had since split the files into finding-meta, assets-parts and finding-filter-bar. The six conflicted web files, the interim HANDOFF rewrite and one unused i18n key were therefore resolved to main's versions. A second merge of main's newer commits hit spurious criss-cross conflicts (two merge bases: 8c80546 and 429403f) and was also resolved to main. The branch tree now equals main (6f8dbac). HANDOFF Current state, Open work (E10) and the migration gotcha now say c-d059ae is on main. scripts/verify.sh --keep-going passed (exit 0); the first run was stopped at a 10-minute background limit, and the rerun finished. **Next:** The branch ej/20261124-170322-736db7 holds nothing beyond main and can be deleted, which needs Ian's go-ahead. The card c-d059ae can be closed as landed. The commits 47b0188, 7f0267a and 32c4f3d are local only and have not been pushed. **Decided:** Resolved every conflict to main because main already contained the branch's intent in a later, refactored form (and added accessibility labels on the anchor picker); keeping the branch side would have reintroduced the pre-split code and files over the 600-line limit. For the criss-cross merge, the branch tree was identical to an ancestor of main, so main's tree is the exact correct result.
- _Older hand-offs, a line each; `ej handoff log` has them whole:_
- **2026-12-06 12:12 MST** · me · `h-40d46d` — Deduplicated archived decisions for c-56f7ff and documented an idempotent size-fitting check. **Next:** No remaining work for c-56f7ff.
- **2026-11-30 07:36 MST** · codex-mcp-client · `h-8762b8` — Recovered and preserved the seeded role-gating browser probe and supporting files; reconciled the branch with main, which already contains the later UI gating implementation. **Next:** Run the role-gating probe when its isolated stack is available; existing c-80fe4e tracks remaining role-probe coverage.
- **2026-11-29 18:15 MST** · me · `h-5cf89a` — c-26eeb5: verified existing worker settings startup synchronization with five consecutive full PostgreSQL server suite passes **Next:** No traffic switch follow-up remains.
- **2026-11-29 16:34 MST** · me · `h-cf383c` — c-8b8c4a: removed temporary shared agent floor cleanup; seven root floor tests and install test pass in golang:1.26.11-bookworm with NET_ADMIN. **Next:** No follow-up for c-8b8c4a.
- **2026-11-29 15:06 MST** · me · `h-76c656` — c-427e0d: synchronize traffic capture test with the initial worker settings poll. **Next:** Complete PostgreSQL repeated test verification.
- **2026-11-29 14:21 MST** · claude-code · `h-9652aa` — E8 follow-up (c-f1518c): verification-only session.
- **2026-11-29 13:16 MST** · codex-mcp-client · `h-8c3e7b` — Resolved the E3 branch merge with main; main already incorporates the RSI work and subsequent safeguards. **Next:** Complete verification and the merge commit.
- **2026-11-29 12:57 MST** · codex-mcp-client · `h-1f4da5` — Reconciled the governance UI branch with main; verification in progress. **Next:** Complete verification and the merge commit.
- **2026-11-29 12:07 MST** · codex-mcp-client · `h-73907c` — Reconciled the E2 branch with main, retaining newer integration, role-gating, lane and executor safety changes; verification run in progress. **Next:** Complete verification and the merge commit; main advanced during reconciliation, so merge its current tip afterward.
- **2026-11-29 10:06 MST** · codex-mcp-client · `h-683511` — Resolved merge conflicts with main, preserving the real-cluster install kit and newer distributed testing records. **Next:** Run the real-cluster install checks when the cluster and model credentials are available (c-620510).
- **2026-11-29 08:56 MST** · codex-mcp-client · `h-c67527` — Fix web-e2e workflow validation: move runner.temp to step env; actionlint passes. **Next:** Run the corrected workflow on a pull request and verify the web-e2e job passes; prior local ImportID mutation failed as expected.
<!-- /composite:deltas -->

_(written by `merge_handoff`)_

## Updating this document

Keep the sections above in the standard form. Refresh **Current state** (dated stamp) and **Triage**
at the end of any session that changed code/state/config/plans; add or close GitHub issues and record
**Decisions** with their reason. `merge_handoff` writes the Deltas block and the one-line stamp — do
not hand-maintain a history chain in Current state. When fitting this handoff to its size budget,
check each decision against `docs/decisions.md` before moving it: skip an already archived decision
(including differently worded copies), retaining the newest wording and any distinct facts in one block.
Only append decisions absent from the archive; repeating the same move must add nothing.
