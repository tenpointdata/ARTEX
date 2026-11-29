# HANDOFF.md — ARTEX

**Last updated:** 2026-11-29: reconciled E2 with main, including c-ea60a0 scanner ingest and migration 0034. Also c-965b0e/c-775dc2: Docker named volumes, exit 78 hold, unhealthy HEALTHCHECK on an isolation refusal. Earlier hand-offs are under Deltas and in `ej handoff log`.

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

**2026-11-29 — `c-aed5fd` (review):** methodology `["none"]` = no checklist; `PATCH /api/tasks/{id}`
edits it (next planner round follows); UI: picker, overview.

**2026-11-24 — Bootstrap barrier (`c-cea6ac`; in review).** A main-agent `add_intent` (or `POST /api/active`,
a rerun) during round-0 goal decomposition used to start the engine early. The goalless planner branch
then persisted `done` before any goal existed (c-4c8fd6 task 2). Now `Engine.Run` and admission hold
back while `startTaskEngine` decomposes (`server/engine_bootstrap.go`, test
`TestRevivalDuringBootstrapDoesNotStartEngine`). Timeline and analysis: `docs/handoff/c-cea6ac-bootstrap-race.md`.
Open: c-3d7433 (a restart mid-decomposition).

**2026-11-29 — E2 merge reconciliation:** retained the later integration, role-gating, source-lane and test-harness changes alongside the E2 import filter.

**2026-11-29 — c-ea60a0 (review):** agent scan ingest on `scanimport`; see `docs/handoff/2026-11-29-scan-ingest-unify.md`.

**2026-11-29 — SSE merge recovery:** merged main into the c-13e86c branch; main already includes the same-origin stream fix and its tests, including the later web refactor.

**2026-11-24 — goals decomposer stops on terminal tasks and caps its output (`c-7361b4`, in review).**
The `goals` runtime refuses LLM calls once its task is done/failed/timeout
(`server/task_llm_terminal.go`, gate list `terminalGatedAgents`), and `createGoals` cancels an
in-flight decomposition when the task turns terminal (no fallback goal is written then). The decomposer
caps replies at `agent.GoalsMaxTokens` = 8192 (a tighter profile cap wins) and a run at 10 minutes.
Tests: `server/task_llm_terminal_test.go`, `agent/goals_cap_test.go`. Not re-run live against Ollama.

**2026-11-24 — client_read console (`c-7c4715`, in review):** company-bound Reports and Findings; implementation and verification details in `docs/handoff/2026-11-24-client-console-merge.md`.

**2026-11-24 — SSE 401 after console login (`c-13e86c`, fixed; pre-E5).** Streams are same-origin only
(`web/src/lib/sse.ts`), dev gzip off, `openSSE` writes `: open`. Test `server/activity_stream_auth_pg_test.go`;
browser-checked on the E5 stack.

**2026-11-24 — Per-role output caps (`c-83ae7b`, in review).** Profile `max_tokens`=0 now means the role
default (`agent/reply_caps.go`: 16384 for planner/worker/mainagent/chat), not norma's 32768. Tests in
`agent/reply_caps_test.go`. Not checked: a live benchmark run for truncation. Split out: `c-cea6ac`.

**2026-11-29 — E7 merge recovery:** merged main into `ej/20261124-164948-393f2a`. Main already contains the later drain-ack and worker settings follower implementations; the older duplicate implementations were removed. Historical E7 follow-up notes remain in `docs/handoff/2026-11-24-e7-followups.md`.

**2026-11-24 — per-task uid follow-up (`c-e70e5c`, in review).** Restart releases the uids of tasks that ended while the server was down; run-key ownership changes lock per key. Detail: `docs/handoff/2026-11-23-security-audit-operator-changes.md`.

**2026-11-24 — E7 TLS hop, single Docker host (`c-6e9c74`, done):** see `docs/handoff/2026-11-24-e7-tls-hop-compose.md`.

**2026-11-24 — Finding detail hides controls the role is refused (`c-81193b`; landed with `c-119206`).** Main's
page-level gating (pickers need `review`) is kept; the retest and traffic panels also gate themselves on `operate`
(Start retest, retest session links, Link traffic/edit/reorder/remove), so the "Inherited evidence" badge shows
only for inherited findings. The c-119206 import-form gate (`canImport`) and `scripts/e2e/roles-e2e.js` (called
from `integrations-e2e.js`; needs `ARTEX_E2E_DSN`) came with this branch.

**2026-11-29 — E6 cost view + OTLP export land with this branch (`c-cb0093`, `c-f4a69d`, `c-990198`,
`c-888292`).** Legacy archives get `cost_cells` backfilled on start, so `archived_omitted` reaches 0. Not
checked: the page in a browser (`c-4c8fd6`), an S3-stored legacy package. Detail and decisions: `docs/handoff/2026-11-24-e6-cost.md`.

**2026-11-24 — Real-cluster install kit (`c-620510`, E7; blocked on a human).** On `ej/20261124-173856-b39c78`. `deploy/lab/values-multihost.yaml` (renders/lints), runbook
`deploy/lab/README.md` "Real cluster", and `scripts/k8s-install-checks.sh NS [RELEASE]`, which prints the check
table. Not run on any cluster.

**2026-11-24 — Worker nodes sweep local files of retired tasks (`c-1bbeb6`, E7; in review).**
`server/worker_node_sweep.go`: on start-up and every 10 min, the worker dispatch loop lists `tasks/<T>`,
`spill/tasks/<T>` and `transcripts/exp<E>-…`, asks `db.RetiredTasks` (`db/task_retirement.go`) which are deleted,
archived or gone, and removes them through `.delete-staging` (the delete path's `stageTaskPaths`, split out of
`stageTaskFiles`). It skips tasks whose loops still run on the node; a DB error removes nothing. Verified on
Postgres 16: `TestWorkerNodeSweepsRetiredTaskFiles` (delete + real archive job, intents run on a worker node)
and `TestRetiredTasks`; `scripts/verify.sh` passes. Documented in `docs/DISTRIBUTED.md` "Local files on worker nodes".
Worker-node tests must call `keepControlLive` (workers claim nothing without a live control node); `TestWorkerNodeFollowsTrafficCaptureSwitch` is flaky on main too, card `c-427e0d`.

**2026-11-24 — E7 c-677166 + c-6bcdd3 land together, one relay helper (`c-ccc7a8`, in review)** on
`ej/20261124-185428-8c1cc4`. It merges `ej/20261124-172031-c2bb7b` (c-6bcdd3, carrying c-20c400, c-d4946f,
c-8cfbfe and the E7 stack) and `ej/20261124-163818-870578` (c-677166, proxy-hop TLS), so **c-677166 is already on main;
landing this lands c-6bcdd3 and the shared helper**. The two had each extracted the loopback-relay
bookkeeping from `traffic/scope_relay.go`; now `traffic/conn_relay.go` `connSet` is the only helper
(`relay_conns.go`/`relayConns` is gone). `connSet` owns the listener (`newConnSet`, `listenLoopback`),
`serve` (capped accept loop), `close` (once: listener + tracked conns), `track`/`trackPair`, `splice`, and
`pipeBoth` (full duplex from buffered readers). ScopeRelay, CredentialRelay, TLSRelay and ProxyTLSFront all use
it. The kind run (c-67993f, below) used a throwaway merge of these two branches. Verified: `go build ./...`, `go vet`,
`go test ./traffic` (and `-race` on the relay tests), `go test ./server ./db ./cmd/...`. Not re-run: the live kind lab.

**2026-11-29 — E7 worker file and transcript sharing (c-43dbfc).** This branch adds transcript sharing and worker run-file archival, with migrations renumbered to 0031 and 0032 after main’s 0030 so existing installations can upgrade. See `docs/DISTRIBUTED.md` for the design. Follow-ups: c-1e3b53 (pull files on rerun), c-1bbeb6 (worker disk cleanup).

**2026-11-24 — restart during round-0 decomposition (`c-3d7433`; in review).** Startup restore
(`restoreRunMode`, `server/server.go`) bootstraps an unpaused task with no goal nodes and no planner round besides
round 0 (`needsGoalBootstrap`, `server/goals.go`); `resumeAdmissionMode` uses the same check. Partial goal sets
after a restart: `c-19089f`.

**2026-11-29 — E2 web-e2e CI validation fix (c-1198a2).** The job on main failed workflow validation before jobs started: `runner.temp` is unavailable in job-level env. Moved TMPDIR to the e2e step; actionlint passes. Prior local run passed 23 checks and failed four with the ImportID filter disabled. A new pull-request Actions run and its success remain unverified; this worktree cannot push.

**2026-11-29 — E2 browser e2e runs in CI (`c-1198a2`).** `.github/workflows/ci.yml` has a `web-e2e` job
(pinned actions, `postgres:16-alpine` with an empty `artex_e2e` database as `ARTEX_E2E_PG_DSN`, Playwright
from `docker/playwright`'s lockfile via `NODE_PATH`, `~/.cache/ms-playwright` cached, the kept work dir's
`shots/` and `*.log` uploaded on failure). The scenario failed on main (strict-mode: Lanes' `DAST 3` link
also matched `3`); the fix 7f2da2d9 from an unmerged branch is cherry-picked. Reproduced the job's steps
locally: 23/23 PASS; with the `ImportID` filter disabled in `db/findings.go` it fails (4 FAIL). Not yet
seen: a run on GitHub Actions (needs a PR).

**2026-11-29 — E2 UI: background ticket sync interval, and Sync continues while `more` (`c-224317`), landed with this merge.**
Integrations page: a "Background sync every N min" field, shown to admins only, since PUT /api/settings is admin
(`ticket_sync_interval_min`; empty or 0 = off, at most 1440; saves on blur or Enter; `_components/sync-interval.tsx`).
Sync loops capped batches (`runSync` in `web/src/lib/integrations.ts`, at most 50 batches per click, live count;
"Sync more" continues a capped pass) and is shown to operators. A 409 shows "sync already running" as info.
The backend is on main via #80. Verified: web type-check, i18n, integrations unit tests. Not verified: in a browser. The backend part, c-da9198, reached main via #80.

**2026-11-26 — DVGA ground truth:** `scripts/benchmark/ground_truth/dvga.json` v3 retains 12 source-cited entries. Card `c-085c80` was reviewed against upstream 2.2.0; v3 corrects upload failure side effects and limits the trace claim to GraphQLError. Benchmark unit tests passed. First live evaluation remains `c-f1518c`.

**2026-11-29 — 2026-11-23 audit Low items (`c-cc25b6`) merged with main.** Main already had the
netguard notify guard, SOCKS5 auth/ECDSA CA (with the remote-scope fix) and sealed `llm_records`/`server_logs`;
this merge adds the rest (the auth part also reached main separately via the `worktree-agent-a44bf6f2…` merge; both resolutions agree): RSI lessons scoped per engagement and scrubbed (migration renumbered to
`0030_lesson_scope_scrub.sql`; `ARTEX_RSI_LESSONS_SHARED` opt-in; the `adopted` mode is scoped the same
way, the `bench` pin is not); console CSP with inline-script hashes, no remote Markdown images,
least-privilege extension; `ARTEX_ALLOWED_HOSTS` Host allowlist (421 otherwise); every session token
(legacy and console-user) carries a `jti` that logout revokes server-side (stored in `settings`,
survives restart; tokens without a `jti` are refused, so upgrading signs everyone out once); legacy
tokens need an exact password-version match; login limit keys IPv6 by /64 plus a global
100-failures/minute ceiling that also counts console-user logins; CI actions pinned to verified SHAs,
image bases by digest, hash-locked bbot/Playwright installs, read-only workflow tokens. Not run:
`verify.sh --full`, a Docker build of the new `Dockerfile`, a browser check of the CSP/Host guard.

**2026-11-29 — E7 proxy-hop TLS (`c-677166`) is on main.** The control node runs `-proxy-tls`
(`ARTEX_PROXY_TLS_ADDR`), a TLS front for the recording proxy (`traffic/proxy_tls_front.go`). Its loopback
connections are marked remote (`sink.fronted`), so a client without a token is still refused. A worker
with `ARTEX_CONTROL_PROXY=https://…` runs a loopback `traffic.TLSRelay` pinned to `ARTEX_CONTROL_CA`
(`ARTEX_CONTROL_PROXY_TLS_NAME` overrides the name). Helm and compose default to it; see
`docs/DISTRIBUTED.md` "Transport". Three review findings are still open; they are on the triage line
for c-677166.

**2026-11-28 — E1 merge recovery:** main already contains the reporting implementation and migration 0029. An interrupted replay of its older migration 0017 was aborted and this branch fast-forwarded to main. Added the missing Turkish and Chinese report-branding strings that blocked the i18n check. PostgreSQL-dependent tests require `ARTEX_PG_DSN`.

**2026-11-24 — c-7651e5 (E10 follow-up; in review):** findings stat cards honour `lane`/`import_id`
(`db.FindingStatsFor`, `GET /api/exploration/findings/stats`; test `TestFindingStatsByLaneAndImport`); task
detail takes `?tab=graph&node=<id>` and the Past imports Fact node cell links there. Not checked in a browser.

**2026-11-26 — E8 live held-out run remains open (card `c-f1518c`).** Docker Desktop was started; the existing
`artex-artex-1` is not established as a disposable bench. No subject or independent judge credentials were
available in the shell; no suite run or prompt restoration comparison occurred. Drost checkout
`762d2872dff7a9b30fde4c3c16cbb4cdeee7b208` contained all ten held-out IDs. DVGA 2.2.0 returned an empty
response on its published port by default and HTTP 200 with `WEB_HOST=0.0.0.0`; the image target now declares
that environment and the runner forwards it. 69 benchmark unit tests pass. The existing instance rejected
the runner's key-minted JWT with 401; current auth enforces a password-version claim. Before running, provide
a dedicated bench and subject/judge configuration, verify target reachability from that bench (Docker Desktop
may need `host.docker.internal`), and compare planner prompts before and after. The checkout under `/tmp` is
temporary; re-check its SHA. See checkpoint `h-38d371`.

**Older 2026-11-24 blocks** (E7 install kit/kind/TLS/stale rows/proof, dashboard push, SSE 401, E4 methodology choice, client_read console) moved to `docs/handoff/2026-11-24-current-state-archive.md`.

**2026-11-24 — Audit Chain newest-first + approval row deep link (`c-601ec6`, in review).** Detail moved to `docs/handoff/2026-11-24-audit-chain-paging.md`.

**2026-11-24 — E5 web UI (`c-869050`, in review).** Detail moved to `docs/handoff/2026-11-24-e5-web-ui.md`.

**2026-11-24 (c-0d277f, in review)** — RSI arm ledger + suite pre-registration (migration **0033**); decisions in `docs/handoff/2026-11-24-rsi-gate.md`.

**2026-11-24 (c-d25ff9, E3)** — RSI Loop C gate and Loop B lesson graduation built, flag off (`ARTEX_RSI_LOOP`). Detail moved to `docs/handoff/2026-11-24-e3-rsi-loops.md`.

**2026-11-24 (c-c0bb07, E4)** — OWASP WSTG 4.2 and API Top 10 2023 checklists drive coverage (`methodology/`). Detail moved to `docs/handoff/2026-11-24-e4-methodology-coverage.md`.

Older Current state blocks (bench subject image, E5 governance, client binding, the 2026-11-23 audit fixes,
the full Docker image, the E8 suite) are in `docs/handoff/2026-11-24-current-state-archive.md`.

**2026-11-29 — c-4ee114 branch merged onto main's layout.** Main already carried the c-92bb52 gates (ported by c-bd9b7a), the c-119206 integrations gates, and RouteGuard for `/system/logs`. So this branch's duplicates were dropped in favour of main's files. Only two fixes main lacked were re-applied: the Assets selection checkboxes (row and select-all) now render only with operate (`function/assets/_components/asset-rows.tsx`, `asset-table.tsx`), and the task Credentials tab shows errors through `errorText`.

**More 2026-11-24/25 blocks** (c-da9198 on main via #80, role route guard c-bd9b7a, SOCKS5 auth fix c-831dfa, signed webhooks c-c2bdc8, the RSI proposer/drafter, the LLM sampling pin c-d73308, E9 c-f729e8 and c-4b7989, the live scope-relay harness c-517c2d, E1 reporting c-8f9cca, bbot executor home c-1229ff): `docs/handoff/2026-11-29-current-state-archive.md`.

- Docker Compose keeps `/app/data`, `/app/keys`, `/app/skills` in named volumes (`artex_data`,
  `artex_keys`, `artex_skills`), not `./data` etc. (card `c-775dc2`, branch `ej/20261123-192351-fab3f4`).
  Docker Desktop file sharing ignores Unix permissions, so bind mounts let the executor write the key
  dir and the isolation self-test refused the start. `docker-compose.bind.yml` restores host dirs on
  Linux only. A refused isolation start exits 78; `start.sh` prints the remedy and does not relaunch.
  In the image (`ENV ARTEX_HOLD_ON_REFUSAL=1`) it then holds idle until `docker stop` and writes
  `/run/artex-refused` (root-only); the image `HEALTHCHECK` reports unhealthy while that marker exists
  or `/api/health` stops answering, and start.sh clears a stale marker at start (card `c-965b0e`).
  Outside Docker it exits 78 as before. Verified 2026-11-24 on Docker Desktop arm64 with a fresh image
  build: host bind mounts give `Up (unhealthy)` with 0 restarts over 2+ min, remedy as the last log
  lines, `docker stop` in 1 s (exit 78, stays exited); named volumes give `Up (healthy)`; a planted
  marker is gone after `docker restart`; uid 10001 cannot create files in `/run`.
  Not run: a Docker daemon restart or host reboot with a held container (expected: unless-stopped
  starts it, it refuses and holds again). Linux bind-mount path: documented, not run on a Linux host.
  `update.sh` copies an old `./keys`/`./data`/`./skills` into the volumes once;
  `scripts/backup.sh --with-data/--with-keys` archive from inside the container.

## Triage (next handful)

**Agents' lane**
1. *(unclaimed)* — **`go test ./traffic` fails on main** (S), card `c-81b834`: `TestSOCKS5RemoteScope`
   gets auth reply 0x01 since #79's SOCKS5 auth; it stops `scripts/verify.sh` before the web steps. Done = cause found
   (without loosening auth), verify.sh green.
2. *(in review)* — **E7: worker nodes miss other runtime control-node state** (M), card `c-6bcdd3`: lands with
   `ej/20261124-185428-8c1cc4` (c-ccc7a8), which also carries c-20c400 and c-d4946f.
3. *(in review)* — **E9 follow-ups**: `c-4b7989` (per-exchange traffic bulk delete/export) is built on
   `ej/20261124-191203-08f678`. (`c-f729e8`, approvals triage + grouped advance + biome errors, in review on `ej/20261124-175807-17ca91`.) (`c-45c921`, the dashboard push, landed
   on main with E9 in #66.)
   "Done when" is on each card.
4. *(unclaimed)* — **SEC: per-task uid follow-ups** (S each): `c-12df03` (single-uid start-up fails on a
   socket; MCP uid not egress-filtered). "Done when" is on the card. (`c-e70e5c` in review on
   `ej/20261124-140115-a33997`.)
5. *(in review)* — **E5: chain newest-first paging + approval row deep link** (S), card `c-601ec6`, on
   `ej/20261124-180916-b60b04`. (`c-bd9b7a` role guard + c-92bb52
   gates are in review on `ej/20261124-191154-865292`; `c-7c4715`, the client_read console, is in review on
   `ej/20261124-144554-67afc9`.)
6. *(unclaimed)* — **SEC: gorilla/websocket bump, GO-2026-6278** (XS), card `c-c10f2c`; needs network.
   Done = govulncheck clean.
7. *(unclaimed)* — **SEC: upstream-gate residuals** (M), card `c-5a6f96`: task-scoped rules on proxy
   dials, go-mitmproxy keep-alive host pinning, and the global-egress-proxy bypass. Done = a test or a decision for each.
8. *(unclaimed)* — **SEC: logout revocation** (S), card `c-a0af33`. Done = a token replayed after
   logout or a password change gets 401, by a test.
9. *(human)* — **Linux bind-mount path** (XS), cards `c-775dc2`/`c-965b0e` (landed). Done =
   `docker-compose.bind.yml` on a real Linux host starts healthy with 0755/0700 host dirs.
10. *(unclaimed)* — **Land E1 `ej/20261124-083744-02fa3c`** (S), card `c-8f9cca` (in review). Done = PR
   merged to main with migration 0029 still the highest number (renumber forward if main took 0029).
   Then **E1 UI** (M), card `c-fd4abc`: show/edit classification, branding form, HTML export entry.
11. *(unclaimed)* — **E2×E5 tracker RBAC** (S), card `c-5c4009`. Done = tracker create/update/delete
   need admin (like notify channels), push/sync stay operator; RBAC tests pass.
- *(unclaimed)* — **RSI gate web UI** (M), card `c-936308`. Done = adopt/rollback from a proposals table in ≤2 clicks + password.

- *(unclaimed)* — **E7 proxy-hop TLS review fixes** (S), card `c-677166` (built and on main from
  `ej/20261124-163818-870578`): fronted-mark port-reuse race, idle timeout on the front, Accept retry
  (plan in hand-off `h-c56630`). (`ej/20261124-185428-8c1cc4`, c-ccc7a8, is reconciled with main.)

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
- E5 shipped a lightweight artifact (reference, signatory, scope, window, technique classes). Decide
  whether tasks with an artifact must have the target gate forced on (card `c-f4115c` item 2), and
  whether the extra admin-only routes in `server/rbac_policy.go` (tools, MCP, agents, LLM config,
  notify) suit how operators work.

- **E7 on a real multi-machine cluster with a real model** (card `c-620510`): separate hosts, a real CNI
  with `networkPolicy.enabled`, an LLM key and an Ingress with TLS. Follow `deploy/lab/README.md` "Real cluster";
  `scripts/k8s-install-checks.sh` prints the table to paste into docs/DISTRIBUTED.md.

**Blocked**
- *(none)* — `c-1198a2` (E2 e2e in CI) landed as the `web-e2e` job; its first green PR run is still to be seen.

## Set up / run / test / deploy

- **Toolchain:** Go (see `go.mod`), Node (web), Docker + Compose, PostgreSQL. Verified present
  locally: Go 1.27.1, Docker 29.4, Compose v5.1, Node v24.14.
- **Build backend:** `go build ./...` (verified: exit 0).
- **Web deps:** `cd web && npm ci`, then `npx tsc --noEmit` (clean) and `npm run lint` (84 known errors, `c-834a5a`). **Embedded-UI build:** `./build.sh`.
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
- **E2** [`c-6def05`] Backend, UI (`c-597eb6`) and UI follow-ups (`c-2d91eb`) are done, in review on `ej/20261124-150516-d78c96` (see Current state). Follow-ups:
  [`c-119206`]/[`c-81193b`] role-gate the E2 UI controls and finding detail (landed); [`c-1198a2`] e2e in CI (job `web-e2e`, awaiting its first PR run);
  [`c-da9198`] scheduled sync plus a per-tracker lock (on main via #80; UI `c-224317` landed); [`c-c2bdc8`] signed webhooks (on main via #80); [`c-ea60a0`] one parser
  per format, import links 0034 (in review).
- **E3** [`c-d25ff9`] — gate built (in review). Follow-ups: hardening `c-0d277f` (in review), UI `c-936308`, first live run `c-772190`, proposer/critic `c-c89f5b` (on main; follow-ups `c-4bbf29` live run, `c-0aaa24` model drafter in review).
- **E4** [`c-c0bb07`] Methodology-driven coverage: landed 2026-11-24 (see Current state). Follow-ups:
  [`c-ca2bd0`] an operator-chosen methodology per task (landed; "none" + PATCH `c-aed5fd`, in review); [`c-ed937d`] checklist completion in the report export (after E1).
- **E5** [`c-669406`] Engagement governance. The backend is done on `ej/20261124-055929-bd2253`. Follow-ups:
  `c-5b5421` (client binding), `c-869050` (UI, in review), `c-f4115c` (lifecycle gaps), `c-92bb52`
  (role-aware controls on existing pages), `c-7c4715` (client_read console, in review), `c-601ec6` (chain paging + row deep link, in review).
- **TEST** [`c-3157b4`] `TestGateOffTaskIsUnchanged` fails on main with Postgres (also fails before E5).
- **E6** [`c-cb0093`] Cost/observability dashboard + OpenTelemetry export — landing; browser check [`c-4c8fd6`], cost RBAC [`c-9ca57a`].
- **E7** [`c-d60149`] Distributed/remote workers (queue-backed intents) for larger engagements; Helm chart.
  Follow-ups: `c-3b781a` and `c-548e8b` (TLS to the control API) in review; `c-677166` (TLS on the
  proxy hop; on main, review fixes open), `c-29ff19`, `c-43dbfc`, `c-1e3b53`, `c-1bbeb6`, `c-18f7a8`; `c-8cfbfe` (kind install recorded, in review; `c-7ad4da` closed by it).
  From the install: `c-6bcdd3` (other state workers read only at start), `c-d4946f` (egress deny re-resolved;
  in review), `c-597b06` (stale node rows; in review), `c-620510` (real multi-machine cluster, human).
- **E8** [`c-5487e8`] Planner/worker evaluation suite (regression targets, prompt-version A/B via the benchmark gate).
- **E9** [`c-73af97`] Frontend/UX pass (tables over cards, fewer-clicks triage workflow, live engagement dashboard).
- [`c-517c2d`] Live Playwright task check of the scope relay: harness ready (`scripts/live-scope-check/run.sh`); needs only an LLM key.
- [`c-3b9252`] Capture-proxy upstream connection reuse across scopes (rules checked only at dial time).
- [`c-9b48b7`] Report go-mitmproxy keep-alive host pinning upstream; drop `unpinHostChange` once fixed.
- [`c-dadc14`] Verify the security branch on Linux root, in Docker and against Postgres, plus the web typecheck.
- [`c-a0af33`] Logout does not revoke the session token (valid until the 7-day JWT TTL).
- [`c-775dc2`/`c-965b0e`] In review (landed): only the Linux bind-mount path on a real Linux host is unverified.
- [`c-834a5a`] web: 84 pre-existing biome lint errors; `npm run lint` cannot gate CI yet.
- [`c-8d54d5`] Capture proxy: insecure upstream only for in-scope targets.
- [`c-c10f2c`] gorilla/websocket bump (GO-2026-6278).
- [`c-bd9a6d`] Residual gaps from the High/Medium fixes.
- [`c-12df03`] Single-uid start-up fails on a socket in a run dir; MCP uid is not egress-filtered.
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
  [`c-d059ae`] lane in UI and exports (built, in review on `ej/20261124-170322-736db7`);
  [`c-7651e5`] stat cards + fact-node link (built, in review); [`c-c978e3`] SAST-guided runtime verification;
  [`c-5c4009`] tracker RBAC (E2×E5).

- [`c-cea6ac`] Explain how a c-4c8fd6 task reached `done` while its bootstrap decomposition still ran (spike).

## Known issues and gotchas
- **Flaky console-user session right after login** (card `c-e8b027`): `/api/auth/session` sometimes answers
  unauthenticated for a fresh reviewer/client_read token, and the layout logs out. `roles-e2e.js` reports it and signs in again.
- Ticket push/sync of one tracker refuses with 409 while another holds `ticket_sync:<id>`; callers retry rather than wait. The sync cursor is per process (in memory), so a restart or a second instance starts a new pass (an extra visit per link, never a skipped one).
- **PG-backed Go tests on a Mac with a throwaway cluster:** `ARTEX_PG_DSN` must be a `postgres://` URL
  (a key=value DSN makes every PG test skip silently), and Homebrew `postgres` aborts at start
  ("postmaster became multithreaded") unless `LC_ALL` is set. Recipe: `export LC_ALL=en_US.UTF-8;
  initdb -D /tmp/pg/d -U artex -A trust; pg_ctl -D /tmp/pg/d -o "-p 55439 -k /tmp/pg" start;
  ARTEX_PG_DSN=postgres://artex@localhost:55439/artex?sslmode=disable go test ./db ./server`. Under trust auth
  `TestConnectWithoutPasswordRealPG` fails by design, and `TestManagerSOCKS5UDP…` needs 127.0.0.2 (absent on macOS).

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
  0015 and main's 0023 is `0023_distributed_workers.sql`, so c-d059ae's branch drops the renumber. Do
  not land the E10 branch alone: land c-d059ae's branch (it carries E10). A dev database that applied
  E10's `0023_integrations` refuses to start: `DELETE FROM schema_migrations WHERE version IN (23,24)`
  (0015 and 0024 are idempotent) or drop it. Server tests use per-package databases (`artex_server`, `artex_db`, …).
- **E1's migration is 0029** (`ej/20261124-083744-02fa3c`); older notes saying "E1 holds 0017" are stale.
- The RSI gate trusts the judge verdicts in uploaded arm records (it checks the registered run and arm
  ledger, not the grading); the owner reads `report.md` before adopting. The generic
  prompt editor stays an owner path outside the gate and is what the bench harness uses to switch arms.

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
- `server` tests on macOS: `TestManagerSOCKS5UDPOptInAndAssetBlockRuleDropsDatagram` fails because
  127.0.0.2 is not configured on the host (`bind: can't assign requested address`). That's environmental.

- **Guardrails are invariants.** Scope/target gate, interception gate, budgets, noise governor,
  untrusted-output boundary, audit trail — never weaken/bypass/route around them. `RSI.md`
  "immutable surfaces" must never enter an automated search space.
- **Migrations fix forward** — a published `db/migrations/*.sql` is never edited.
- **Audit chain is append-only:** `UPDATE`, `DELETE` and `TRUNCATE` on `audit_chain` fail, and artifact
  rows reject `UPDATE`. A test database that gets polluted has to be recreated, not cleaned. Verify only
  catches a full consistent rewrite by a DB superuser if `head_hash` is compared with a copy kept
  outside the database.
- **Embedded UI** requires `-tags embedui`; a plain `go build` omits the web assets.
- **Root tests on Linux:** run them as root in a container, e.g. `docker run --rm --cap-add NET_ADMIN
  -v "$PWD":/src -w /src -e ARTEX_PG_DSN=postgres://… golang:1.26.11-bookworm go test ./...`. Without
  root, the `*AsRoot` tests skip; without `ARTEX_PG_DSN`, the PG-backed tests skip (macOS runs miss both).
- **Egress probes:** as the executor, `/app/artex __artex-exec-drop 10001 10001 -- curl …`; rule hits
  show up in `iptables -L ARTEX_EGRESS -v -n -x`.
- **Never bind-mount `/app/data`, `/app/keys` or `/app/skills` on Docker Desktop** (macOS/Windows/WSL):
  the isolation self-test fails closed (exit 78). Use the named volumes; `docker-compose.bind.yml` is Linux-only.
  Do not "fix" it with `-dev-insecure-no-isolation`, which hands agents the JWT and secret keys.
- **Secrets** are AES-256-GCM sealed with per-column AAD; losing the key (`keys/secret.key` or
  `ARTEX_SECRET_KEY`) loses stored secrets.

## Decisions

- **2026-11-24** — c-965b0e: on an isolation refusal the container holds idle and reports unhealthy
  (option b) rather than `restart: on-failure` (a): unless-stopped keeps auto-start after a daemon
  restart or reboot, the remedy stays the last log output, and `docker compose ps` shows the failure.
  The marker lives in root-only `/run` so an agent process cannot fake or clear the state.
- **2026-11-23** — Compose uses named volumes by default for data, keys and skills (card `c-775dc2`),
  rather than documenting a Mac-only override: the stock file must start everywhere without weakening
  isolation. Skills became a volume too (not image-only) because the UI writes skills; the cost is that a
  `git pull` no longer updates them automatically (`docker compose cp skills/. artex:/app/skills/`).
  The isolation refusal got its own exit code (78, EX_CONFIG) so `start.sh` can tell it from a crash.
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
- **2026-11-24 c-45c921 (dashboard push):**
  - Change events come from Postgres triggers + `NOTIFY`, not from Go call sites. Findings, approvals and
    task status are written from about a dozen places (agents, imports, restores, retests, target pins),
    and a trigger covers all of them, including writers that are not this process.
  - Frames are hints with ids only. The page re-reads through the normal access-checked endpoints, so the
    stream cannot leak row data. Delivery is lossy (`resync`), and the database stays the source of truth.
  - client_read visibility reuses `FindingMatches` (strict company rule) and `TaskCompaniesIn`. Deletions
    are withheld from client sessions, because their company can no longer be judged; their slow poll
    picks them up.
  - The activity feed and token totals are not pushed (they change on every agent step) and poll every 15s.

- **2026-11-24** — c-18c9c6: bbot's `portscan` (masscan) stays **unsupported** for the executor
  (option a); masscan does not get `cap_net_raw` (option b rejected). Two reasons. (1) It would not
  work without weakening an invariant: the executor runs under no_new_privs (Docker's
  `no-new-privileges` and ARTEX's own `setNoNewPrivs` in `server/execpriv_nnp_linux.go`), which
  ignores file capabilities on execve. Making it work means lifting NNP or granting ambient caps to
  the executor. (2) It would bypass the egress governor: masscan transmits through libpcap/AF_PACKET
  with its own TCP/IP stack, and packet-socket frames skip netfilter's OUTPUT chain, so
  `egress.sh`'s `-m owner --uid-owner` rules never see them. Cloud metadata, the host gateway and the
  API port would be reachable, and raw sockets also allow forged source addresses. The bbot-recon
  skill now says to use `nmap -sT` instead. Revisit only with a server-side (root) port-scan service
  that applies the scope gate and egress denies itself, never by giving the executor raw sockets.
- **2026-11-24** — c-548e8b: the worker pins the control API's CA (`ARTEX_CONTROL_CA`) rather than
  trusting system roots, so a publicly valid certificate for the same name cannot impersonate the
  control node. The recording-proxy hop got TLS later through two relays (c-677166, below). Plain `http://` still works
  with a warning, for existing single-network deployments. Compose uses a new `artex node-tls`
  subcommand because the runtime image has no openssl; it discards the CA key so nothing else can be
  signed with it.

- **2026-11-24** — c-3b781a: worker nodes reach the capture and evidence stores through a control-node
  RPC (option a), not a Postgres capture index (c) or after-the-fact matching (b). (c) is a large
  migration of the sqlite capture and its blob store. (b) binds by guesswork, which the evidence model
  forbids. The RPC authenticates with a sub-key of `ARTEX_SECRET_KEY`, not the scope token: the token
  rides in agent processes' proxy URL, so an agent's shell could have recorded or bound evidence past
  the tool-layer checks. Record/bind/assess run the unchanged control-side code; every agent-side check
  still runs on the worker first.
- **2026-11-24 E10:**
  - Code findings come in through the E2 SARIF import, not a new ingest path: one parser, and one
    provenance table with a `lane` column, instead of a SAST-specific store.
  - A task import writes into the task's exploration graph (a fact for the scan run that `yields`
    finding nodes, `findings.node_id` set), so the existing report, planner tools and exports read one
    record. No new node kind or edge relation, so no CHECK migration.
  - Code is not a new asset type. Code findings anchor to existing runtime assets the operator
    names (`asset_ids`), which is where a SAST and a runtime finding on one application meet. A
    `repository` asset type can come later if a consumer needs it.
  - Imported findings stay unverified leads: excluded from `findings_total`, and `prove_goal`
    refuses them (no verified traffic). Only a reproduced worker finding proves a goal.
  - SCA is classified from typed fields only (tool, advisory-style rule id, manifest file name).
- **2026-11-24 E2:**
  - Imported findings are scanner claims: `unverified`, POE 0, `worker=import:<tool>`. A known dedup
    key leaves the existing finding untouched.
  - Imports register no notification events, so bulk uploads do not flood the channels.
  - Scanner free text goes only into quoted evidence; summary and name come from typed tokens.
  - When both sides changed, the ticket sync lets the tracker win, because remediation is tracked
    there.
  - A tracker destination change drops its ticket links.
  - Evidence goes into a ticket only when `include_evidence` is on, and then with credentials
    redacted.
- **2026-11-24 c-2d91eb (E2 follow-ups):**
  - This branch merges the unmerged E2 UI branch (which carries the backend) instead of waiting, as c-597eb6
    did. Landing it lands E2.
  - `import_id` matches the findings an import **created** (`finding_import_sources.import_id`). A later
    import that only matched one by dedup key does not claim it, so "its new findings" is exact.
  - Migration 0015 was not edited for an `import_id` index: its checksum is enforced, so any database that
    applied it would refuse to start. The filter is an `EXISTS` on the `finding_id` primary key.
  - The import filter lives in the URL, not in the saved list preferences, so it never sticks to a later visit.
  - E2 under E5: a finding's tickets and raw scanner record are operator data (`read`). Trackers are data
    sinks, so their CRUD needs `admin`, the same as notification channels.
  - The e2e uses a production `next build` + `next start` (its `/api` rewrite points at the backend) rather
    than embedding the UI, so the runner never writes into `server/webui/dist`.

- **2026-11-24** — c-13e86c: SSE streams are same-origin only, with no cross-origin override. The cookie is
  the only credential a script-free EventSource can present, and the backend's CORS answers `*`, which a
  credentialed request may not use. Credentialed CORS for dev origins was rejected: cookies are not
  port-isolated, so it would let a page on another port of the same host (a lab target) read the streams.

- **2026-11-24** — c-ca2bd0: the operator's methodology choice is a list column on `tasks`, with an empty
  list meaning automatic, so existing tasks and every other create path (spawn, templates) keep the
  goal-word selection. A non-empty list replaces the automatic set rather than adding to it, which also
  covers excluding a checklist. An unknown id is refused at creation, so a typo never falls back to auto
  without notice. A stored id whose checklist has since been removed is skipped. The migration is
  numbered 0022 (0015–0021 were taken on open branches). c-aed5fd: "none" is a sentinel id
  there, not a mode column (no migration); edits go through task PATCH.
- **2026-11-24** — c-7c4715: the client's pickers are new `/api/me/*` routes rather than opening
  `GET /api/companies` / `GET /api/tasks` to `client_read`: those return operator data (scope rules,
  goal text, tokens, task-wide finding counts that span other clients), and a narrow DTO keeps that out
  by construction. The client task list uses the operator-made company scope rows only (same rule as
  `TaskCompaniesIn`). The Reports page, not a client Dashboard, is the client landing: it covers report
  and outcome per bound task with routes already open to clients.
- Older 2026-11-24 decisions (c-869050, E2 UI c-597eb6, E2): `docs/handoff/2026-11-24-decisions-archive.md`.

## Deltas

<!-- composite:deltas · newest first; Composite rewrites this block on every merge (ej handoff merge / merge_handoff) -->
- **2026-11-24 13:26 MST** · claude-code · `ej/20261124-131356-6e38dd` `62c34d8`→`28bc549` (1 commit) · `h-4efcbc` — c-965b0e done and c-775dc2 landed: merged the unmerged branch ej/20261123-192351-fab3f4 (named volumes, exit 78, start.sh idle hold e1d7a27) and added an image HEALTHCHECK that is unhealthy while start.sh holds on an isolation refusal (root-only marker /run/artex-refused, cleared at start). Verified on Docker Desktop arm64 with a fresh image: bind mounts give Up (unhealthy), 0 restarts over 2+ min, docker stop in 1 s (exit 78, stays exited); named volumes give Up (healthy); a stale marker is cleared by docker restart; uid 10001 cannot write /run. README documents it. scripts/verify.sh passes. Cards closed: c-965b0e, c-775dc2. **Next:** Run docker-compose.bind.yml on a real Linux host (human lane). Optionally restart the Docker daemon with a held container to confirm it refuses and holds again. **Decided:** Option (b), idle hold plus an unhealthy healthcheck, over restart: on-failure. unless-stopped keeps auto-start after a daemon restart or reboot, the remedy stays the last log output, and compose ps shows the failure. The marker lives in root-only /run so an agent process cannot fake or clear the health state. The healthcheck tries HTTP and then HTTPS -k on 127.0.0.1:8787/api/health; a custom -addr port would read as unhealthy.
- **2026-11-29 12:07 MST** · codex-mcp-client · `ej/20261124-150516-d78c96` at `ff624c8`, no commits · `h-73907c` — Reconciled the E2 branch with main, retaining newer integration, role-gating, lane and executor safety changes; verification run in progress. **Next:** Complete verification and the merge commit; main advanced during reconciliation, so merge its current tip afterward. **Decided:** Kept main's later implementations where they already incorporate the E2 work, and restored newer main changes that arrived during the merge.
- **2026-11-29 10:06 MST** · codex-mcp-client · `ej/20261124-173856-b39c78` at `0671cb5`, no commits · `h-683511` — Resolved merge conflicts with main, preserving the real-cluster install kit and newer distributed testing records. **Next:** Run the real-cluster install checks when the cluster and model credentials are available (c-620510). **Decided:** Retain main's successful TLS-enabled kind results and the separate pending multi-host validation.
- **2026-11-29 08:56 MST** · codex-mcp-client · `ej/20261129-085354-00d799` `7771e82`→`aafafd1` (6 commits) · `h-c67527` — Fix web-e2e workflow validation: move runner.temp to step env; actionlint passes. **Next:** Run the corrected workflow on a pull request and verify the web-e2e job passes; prior local ImportID mutation failed as expected. **Decided:** Keep TMPDIR at step scope because runner context is not available in job env.
- **2026-11-29 05:36 MST** · me · `ej/20261129-052117-3cc921` `9f4bf49`→`6956bef` (1 commit) · `h-d73b4f` — Partial E10: expose typed code leads and anchors to the planner; end-to-end verification remains open on card c-c978e3. **Next:** Implement report reproduction lineage and run a vulnerable-app benchmark proving dispatch and a linked runtime finding; test scope and proof invariants. **Decided:** Keep scanner evidence out of the overview; only typed provenance and asset IDs form leads. Existing imports do not have structured CWE.
- _Older hand-offs, a line each; `ej handoff log` has them whole:_
- **2026-11-26 06:24 MST** · claude-code · `h-c34d7f` — E1 client-grade reporting (c-8f9cca) is complete on the backend and ready for review on ej/20261124-083744-02fa3c. **Next:** Push the branch and open a PR to tenpointdata/ARTEX. **Issues:** opened #c-fd4abc.
- **2026-11-26 06:15 MST** · claude-code · `h-da5c31` — c-cc25b6 done on ej/20261124-131958-bab22c: every Low item from the 2026-11-23 audit is fixed. **Next:** Build the Docker image from the new Dockerfile, run scripts/verify.sh --full, check the CSP and Host guard in a browser, then open a PR from ej/20261124-131958-bab22c to main and move card c-cc25b6 t…
- **2026-11-24 17:39 MST** · claude-code · `h-50b1c4` — c-81193b (now in review): the finding detail hides controls the role is refused. Severity/triage-status/report-stage pickers need review; Start retest, Link traffic (edit/reorder/remove) and retest session links need operate. FindingRetestPanel and FindingTrafficPanel gate themselves with useCan. roles-e2e.js asserts reviewer keeps the 3 pick…
- **2026-11-24 17:21 MST** · claude-code · `h-c66079` — c-cea6ac (now in review): explained and fixed why c-4c8fd6 task 2 was `done` mid-decomposition. The main agent's add_intent revived the not-yet-started task (reviveTask → admitTask resume → engine.Run) while round-0 decomposition was running. The planner's goalless branch then persisted `done` once the injected intent finished, and the decomposed goal landed open in a done task. Fix: an Engine bootstrap barrier (server/engine_bootstrap.go). Run is a no-op and admission only confirms status until startTaskEngine finishes decomposing. Test TestRevivalDuringBootstrapDoesNotStartEngine covers the free-slot and at-capacity cases. Timeline: docs/handoff/c-cea6ac-bootstrap-race.md. Opened card c-3d7433. **Next:** c-3d7433 (restart mid-decomposition).
- **2026-11-26 00:18 MST** · codex-mcp-client · `h-67308f` — Completed c-085c80 source review; DVGA ground truth v3 corrects upload side effects and limits trace disclosure to GraphQLError. **Next:** First live held-out benchmark remains c-f1518c; verify.sh requires newer Bash and writable Go cache.
- **2026-11-26 00:11 MST** · codex-mcp-client · `h-38d371` — c-f1518c remains blocked on subject and independent judge configuration. **Next:** Provide dedicated bench subject model and independent judge credentials, validate Docker Desktop target routing, run held-out suite and compare planner before/after.
- **2026-11-24 20:54 MST** · claude-code · `h-575a78` — c-81b834 (also closes card c-1a74a4): #79's SOCKS5 checkCredential looked scope tokens up only in the local registry, so remote-worker tokens got 0x01 before the remote resolver ran. **Next:** Land ej/20261124-204623-7a8920.
- **2026-11-24 20:51 MST** · claude-code · `h-8ecb71` — c-0aaa24 (in review): propose.Drafter hook (Input.Drafter, nil = fixed guidance). **Next:** Land ej/20261124-203755-708a1e.
- **2026-11-24 19:39 MST** · claude-code · `h-be59c2` — c-bd9b7a (in review on ej/20261124-191154-865292): RouteGuard in the (main) layout (route-access.ts resolver from the sidebar's need, tested) sends a role to its landing page without mounting a page it can't see; c-92bb52's useCan gating re-applied onto main'… **Next:** Land ej/20261124-191154-865292 (carries c-80fe4e and c-bd9b7a).
- **2026-11-24 19:35 MST** · claude-code · `h-8712ef` — c-936308 (in review): /system/rsi page — proposals table with newest verdict, expandable per-gate rates (with n), paired gained/lost, regressions with targets, adoption log, prompt-history link; inline Adopt (password + newest evidence_id), Reject, Roll back… **Next:** Land ej/20261124-192153-48c72c.
- **2026-11-24 19:31 MST** · claude-code · `h-8d9748` — c-c89f5b (in review): RSI Loop C proposer. **Next:** Land ej/20261124-192202-fbe9e3. **Issues:** opened #c-0aaa24, #c-4bbf29.
- **2026-11-24 19:12 MST** · claude-code · `h-43b8d4` — c-80fe4e (in review): scripts/e2e/role-probe.sh, a role probe on the integrations.sh harness. **Next:** Land c-92bb52 (ej/20261124-144553-d5978e; main still lacks it, so the probe fails widely on main). **Issues:** opened #c-bd9b7a.
- **2026-11-24 19:11 MST** · claude-code · `h-e9f875` — c-1e3b53 (E7, in review): before worker.Execute a distributed node pulls the stored files of the intent's run dir, the task's spills and the session's sidechains (pullRunFilesFrom), makes the dirs as the run does, then hands what it pulled to the executor (sh… **Next:** Land ej/20261124-185425-cbc1cf instead of ej/20261124-180332-433a2b (it carries it).
<!-- /composite:deltas -->

_(written by `merge_handoff`)_

## Updating this document

Keep the sections above in the standard form. Refresh **Current state** (dated stamp) and **Triage**
at the end of any session that changed code/state/config/plans; add or close GitHub issues and record
**Decisions** with their reason. `merge_handoff` writes the Deltas block and the one-line stamp — do
not hand-maintain a history chain in Current state.
