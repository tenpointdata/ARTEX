# HANDOFF.md — ARTEX

**Last updated:** 2026-11-29 14:21 MST, by claude-code: E8 follow-up (c-f1518c): verification-only session. Earlier hand-offs are under Deltas and in `ej handoff log`.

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

**2026-11-29 — `c-f4115c` (review): E5 lifecycle gaps closed:** archives carry the artifact, an artifact
forces the gate on (gate-off PATCH → 409), expiry/revocation pauses the task, console users change their
own password, 2 s caches (`memo/`) for SSE re-checks and the gate's artifact read. Detail in
`docs/GOVERNANCE.md`; follow-up `c-01377e` (`c-5018f6` done on main).

**2026-11-24 — gorilla/websocket bump (`c-c10f2c`, done):** `v1.5.4-0.20240701034025-d67f41855da4` fixes
GO-2026-6278. `govulncheck ./...` is clean with the pinned go1.26.11 toolchain; `go test ./...` and
`scripts/verify.sh` passed.

**2026-11-29 (merge resolution)** — Merged main into `ej/20261124-114610-cae888`; main already contains the scoped proxy and relay work, including its later distributed-worker and connection-revocation changes.

**`c-2af578` (review):** bbot tools pinned (decision and detail: `docs/handoff/2026-11-24-bbot-tool-pins.md`).
**2026-11-29 — governance UI merge reconciliation:** merged main into the E5 UI branch, retaining later governance, client console, and security changes. Web verification passed. `go test ./...` had one intermittent traffic scope recheck failure; the failing test passed three immediate reruns.

**2026-11-29 — `c-aed5fd` (review):** methodology `["none"]` = no checklist; `PATCH /api/tasks/{id}`
edits it (next planner round follows); UI: picker, overview.

**2026-11-24 — scope relay (`c-a1c0fc`, landed in #22):** Re-verified with the PostgreSQL hook test against a throwaway database, the headless Chrome test, and relay tests under `-race`; all passed. A full live task remains `c-517c2d`.

**2026-11-29 — web lint gate (`c-834a5a`; review):** `cd web && npm run lint` (biome) exits 0 and runs in CI's
`web` job and `scripts/verify.sh`; warnings/infos stay below the gate. A new lint error now fails CI.

**2026-11-24 — Bootstrap barrier (`c-cea6ac`; in review).** A main-agent `add_intent` (or `POST /api/active`,
a rerun) during round-0 goal decomposition used to start the engine early. The goalless planner branch
then persisted `done` before any goal existed (c-4c8fd6 task 2). Now `Engine.Run` and admission hold
back while `startTaskEngine` decomposes (`server/engine_bootstrap.go`, test
`TestRevivalDuringBootstrapDoesNotStartEngine`). Timeline and analysis: `docs/handoff/c-cea6ac-bootstrap-race.md`.
Open: c-3d7433 (a restart mid-decomposition).

**2026-11-29 — E2 merge reconciliation:** retained the later integration, role-gating, source-lane and test-harness changes alongside the E2 import filter.

**2026-11-24/29 — agent egress floor (`c-b73542`, `c-02e554`, `c-7e0087`, in review; merged onto main 2026-11-29).**
On Linux with the privilege drop on, each server installs its own iptables chain `ARTEX_AGENT_FLOOR_<exec uid>`
(`server/egress_floor*.go`, rules by `ownerfw/`). The chain refuses metadata and link-local addresses to its agent uids.
It is rebuilt atomically, re-checked every 60 s, and leaves other servers' chains alone. The isolation self-test
dials metadata as the executor. Detail and verification: `docs/handoff/2026-11-24-agent-egress-floor.md`.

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

**Moved 2026-11-29** (size budget): the c-ccc7a8 E7 relay-helper block and the c-cc25b6 audit-Low merge block are in `docs/handoff/2026-11-24-current-state-archive.md`.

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

- `c-12df03` (2026-11-24, merged onto main's restore-based `egress.sh` on 2026-11-29): the single-uid
  start-up share walk skips an entry it cannot open (a stale ssh ControlMaster socket) instead of failing
  start-up (`server/execpriv_share_unix_test.go`); `egress.sh` also jumps the MCP uid
  (`ARTEX_EXEC_MCP_UID`, default exec uid + 1) to `ARTEX_EGRESS`, and an unreadable value fails closed.

- Docker (`c-775dc2`, `c-965b0e`): data/keys/skills are named volumes; an isolation refusal exits 78 and, in
  the image, start.sh holds idle with an unhealthy `HEALTHCHECK` instead of restart-looping. Verified on
  Docker Desktop 2026-11-24; detail in `docs/handoff/2026-11-24-docker-isolation-refusal.md`.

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
4. *(in review)* — **SEC: per-task uid follow-ups** (S each): `c-12df03` (single-uid start-up fails on a
   socket; MCP uid not egress-filtered), on `ej/20261124-114608-2455e2`. (`c-e70e5c` in review on
   `ej/20261124-140115-a33997`.)
5. *(in review)* — **E5: chain newest-first paging + approval row deep link** (S), card `c-601ec6`, on
   `ej/20261124-180916-b60b04`. (`c-bd9b7a` role guard + c-92bb52
   gates are in review on `ej/20261124-191154-865292`; `c-7c4715`, the client_read console, is in review on
   `ej/20261124-144554-67afc9`.)
6. *(unclaimed)* — **SEC: upstream-gate residuals** (M), card `c-5a6f96`: task-scoped rules on proxy
   dials, go-mitmproxy keep-alive host pinning, and the global-egress-proxy bypass. Done = a test or a decision for each.
7. *(unclaimed)* — **SEC: logout revocation** (S), card `c-a0af33`. Done = a token replayed after
   logout or a password change gets 401, by a test.
8. *(human)* — **Linux bind-mount path** (XS), cards `c-775dc2`/`c-965b0e` (landed). Done =
   `docker-compose.bind.yml` on a real Linux host starts healthy with 0755/0700 host dirs.
9. *(unclaimed)* — **Land E1 `ej/20261124-083744-02fa3c`** (S), card `c-8f9cca` (in review). Done = PR
   merged to main with migration 0029 still the highest number (renumber forward if main took 0029).
   Then **E1 UI** (M), card `c-fd4abc`: show/edit classification, branding form, HTML export entry.
10. *(unclaimed)* — **E2×E5 tracker RBAC** (S), card `c-5c4009`. Done = tracker create/update/delete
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
- **E2** [`c-6def05`] Backend, UI (`c-597eb6`) and UI follow-ups (`c-2d91eb`) are done, in review on `ej/20261124-150516-d78c96` (see Current state). Follow-ups:
  [`c-119206`]/[`c-81193b`] role-gate the E2 UI controls and finding detail (landed); [`c-1198a2`] e2e in CI (job `web-e2e`, awaiting its first PR run);
  [`c-da9198`] scheduled sync plus a per-tracker lock (on main via #80; UI `c-224317` landed); [`c-c2bdc8`] signed webhooks (on main via #80); [`c-ea60a0`] one parser
  per format, import links 0034 (in review).
- **E3** [`c-d25ff9`] — gate built (in review). Follow-ups: hardening `c-0d277f` (in review), UI `c-936308`, first live run `c-772190`, proposer/critic `c-c89f5b` (on main; follow-ups `c-4bbf29` live run, `c-0aaa24` model drafter in review).
- **E4** [`c-c0bb07`] Methodology-driven coverage: landed 2026-11-24 (see Current state). Follow-ups:
  [`c-ca2bd0`] an operator-chosen methodology per task (landed; "none" + PATCH `c-aed5fd`, in review); [`c-ed937d`] checklist completion in the report export (after E1).
- **E5** [`c-669406`] Engagement governance. The backend is done on `ej/20261124-055929-bd2253`. Follow-ups:
  `c-5b5421` (client binding), `c-869050` (UI, in review), `c-f4115c` (lifecycle gaps, in review; follow-ups `c-5018f6`, `c-01377e`), `c-92bb52`
  (role-aware controls on existing pages), `c-7c4715` (client_read console, in review), `c-601ec6` (chain paging + row deep link, in review).
- **TEST** [`c-3157b4`] `TestGateOffTaskIsUnchanged` fails on main with Postgres (also fails before E5).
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
- [`c-a0af33`] Logout does not revoke the session token (valid until the 7-day JWT TTL).
- [`c-775dc2`/`c-965b0e`] In review (landed): only the Linux bind-mount path on a real Linux host is unverified.
- [`c-8d54d5`] Capture proxy: insecure upstream only for in-scope targets.
- [`c-bd9a6d`] Residual gaps from the High/Medium fixes.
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
  [`c-d059ae`] lane in UI and exports (built, in review on `ej/20261124-170322-736db7`);
  [`c-7651e5`] stat cards + fact-node link (built, in review); [`c-c978e3`] SAST-guided runtime verification;
  [`c-5c4009`] tracker RBAC (E2×E5).

- [`c-cea6ac`] Explain how a c-4c8fd6 task reached `done` while its bootstrap decomposition still ran (spike).
- [`c-7e0087`] Agent egress floor, one chain per server: in review (with `c-02e554`, `c-b73542`); follow-up [`c-8b8c4a`] drops the legacy shared-chain removal one release later.

## Known issues and gotchas
- **Bumping bbot fails the image build** until `docker/bbot-tools.lock` and the deps_pip list in
  `docker/bbot-requirements.in` match it (see `docs/handoff/2026-11-24-bbot-tool-pins.md`).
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
- `server` tests on macOS: `TestManagerSOCKS5UDPOptInAndAssetBlockRuleDropsDatagram` fails because
  127.0.0.2 is not configured on the host (`bind: can't assign requested address`). That's environmental.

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
- **egress.sh MCP uid:** unmerged commit `5be8c4b` (branch `ej/20261124-092031-1d05de`, `c-bd9a6d`) adds a
  looser MCP-uid rule to `egress.sh`; when merging it, keep main's (fails closed on a bad `ARTEX_EXEC_MCP_UID`).
- **Secrets** are AES-256-GCM sealed with per-column AAD; losing the key (`keys/secret.key` or
  `ARTEX_SECRET_KEY`) loses stored secrets.

## Decisions

- **2026-11-24** — E5 lifecycle (c-f4115c): an artifact *forces* the target gate (refuse turning it off,
  409) rather than recommending it, because with the gate off the scope sees only declared targets and
  platform dials. Expiry/revocation pauses the task (unconditionally, no setting) and blocks resume until
  a new version: pausing is reversible and the gate already refuses every target call. A window that
  has not started does not pause. Password self-service extends the existing `/api/auth/change-password`
  instead of adding `/api/users/me/password`: the UI already calls it and it is already rate-limited.
  Archives keep the artifact rows with the stub (gate still applies on restore; no DELETE audit noise)
  and carry them in the package; restore re-creates missing versions under its own audit actor using
  `SET CONSTRAINTS trg_engagement_authorizations_audit IMMEDIATE` for that one insert (0018 reads
  `artex.actor` at commit, so a transaction-wide actor would relabel the restored intercept rows).
  Caches: one generic `memo` package (TTL + race-safe invalidation), 2 s, invalidated by every write
  through `db`; the first auth check of a request stays uncached.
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
  expired session still redirects from every route. Still open: the unmerged c-f4115c branch
  (`ej/20261124-133353-5aceb1`) adds `changeUserPassword` with its own
  `writeErr(w, 401, "Current password is wrong")`, and `server/user_password_pg_test.go` pins that 401.
  Whoever merges it must flip both to 403.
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
- Older 2026-11-24 decisions (c-869050, E2 UI c-597eb6, E2): `docs/handoff/2026-11-24-decisions-archive.md`.

## Deltas

<!-- composite:deltas · newest first; Composite rewrites this block on every merge (ej handoff merge / merge_handoff) -->
- **2026-11-29 14:21 MST** · claude-code · `ej/20261124-084831-a789ce` `8effd6c`→`cf4418d` (50 commits) · `h-9652aa` — E8 follow-up (c-f1518c): verification-only session. Settled the HANDOFF.md merge conflict so ej/20261124-084831-a789ce merges cleanly into main (took main's newer curated Last-updated stamp and Deltas block — E8 d9781b8 is already an ancestor of main, so my branch's older delta lines were superseded). No code changes: main already carries every harness fix this card anticipated. Independently live-verified the one credential-free check that matters: pulled dolevf/dvga:2.2.0 and ran it both ways — default bind is unreachable through the published port (HTTP 000, app binds 127.0.0.1 inside the container), WEB_HOST=0.0.0.0 returns HTTP 200. Dry-ran the suite→run_bench→docker plumbing: it emits `--env WEB_HOST=0.0.0.0`, and heldout-v1's dvga target already sets it (regression-guarded by test_eval_suite.test_dvga_image_environment_is_forwarded). Confirmed the PUT /api/agents/{key}/prompt lowercase-key decode by code (struct{Template,Note string}, no json tags; Go matches case-insensitively; mgmt_test.go already exercises it). 72 benchmark unit tests pass (python3 -m unittest discover -s scripts/benchmark). **Decided:** Took main's side for both HANDOFF.md conflict regions because E8 (d9781b8) is already an ancestor of main and main's handoff log is the curated, newer history; re-applying this branch's superseded 2026-11-24 delta lines would reintroduce drift. Did not launch the live suite: it is blocked on credentials only the engineer can provide, and is a multi-hour, heavily-billed run that must be started deliberately, not speculatively. Did not mutate prompts on the running artex-artex-1 instance (could not confirm it is a disposable bench instance); the prompt-restore path is already covered by test_eval_suite, so live mutation was unnecessary.
- **2026-11-24 13:50 MST** · claude-code · `ej/20261124-133353-5aceb1` `bc44469`→`9830ac9` (2 commits) · `h-2d8bcf` — c-f4115c (now in review): closed the six E5 artifact lifecycle gaps on a branch that merges the E5 + client_read branch (ej/20261124-110647-182fa9, PR #16). Archives carry engagement_authorizations and restore re-creates missing versions; an artifact forces the target gate on (PATCH gate-off → 409); the scheduler pauses tasks whose artifact expired or was revoked, and resume is refused until a new version; console users change their own password through /api/auth/change-password (version compare-and-swap, sessions end); SSE re-checks and the gate's artifact read go through 2 s caches on a new generic memo/ package, invalidated by every db write. PG tests for each, mutation-checked; verify.sh (with web steps) passes. Board cards opened: c-5018f6, c-01377e. **Next:** Land PR #16 (E5) and c-5b5421's branch first, then this branch. c-01377e: UI for the gate requirement and authorization_ended pauses (after c-869050). c-5018f6: wrong current password returns 401, which the web client treats as logout. Not checked: a live task paused by the scheduler at not_after (the sweep is tested directly). **Decided:** An artifact forces the target gate (refuse turning it off) instead of recommending it. Expiry/revocation pauses unconditionally and blocks resume; a not-yet-started window does not pause. Password self-service extends the existing /api/auth/change-password rather than adding /api/users/me/password (UI already calls it; already rate-limited). Archive keeps artifact rows with the stub and carries them in the package; restore uses SET CONSTRAINTS IMMEDIATE on the one artifact audit trigger so re-created rows get actor archive-restore without relabelling restored intercept rows. One generic memo cache (TTL + race-safe invalidation), 2 s; a request's first auth check stays uncached.
- **2026-11-29 13:16 MST** · codex-mcp-client · `ej/20261124-123227-78bd3b` at `2f9316e`, no commits · `h-8c3e7b` — Resolved the E3 branch merge with main; main already incorporates the RSI work and subsequent safeguards. Verification is in progress. **Next:** Complete verification and the merge commit. **Decided:** Retained main's later RSI implementations, including suite registration and lesson scope protections, because they include and extend this branch's changes.
- **2026-11-29 12:57 MST** · codex-mcp-client · `ej/20261124-132958-94f4bf` at `f0debbf`, no commits · `h-1f4da5` — Reconciled the governance UI branch with main; verification in progress. **Next:** Complete verification and the merge commit. **Decided:** Retained main's later governance and client console implementations where they incorporate the branch's original work.
- **2026-11-29 12:07 MST** · codex-mcp-client · `ej/20261124-150516-d78c96` at `ff624c8`, no commits · `h-73907c` — Reconciled the E2 branch with main, retaining newer integration, role-gating, lane and executor safety changes; verification run in progress. **Next:** Complete verification and the merge commit; main advanced during reconciliation, so merge its current tip afterward. **Decided:** Kept main's later implementations where they already incorporate the E2 work, and restored newer main changes that arrived during the merge.
- _Older hand-offs, a line each; `ej handoff log` has them whole:_
- **2026-11-29 10:06 MST** · codex-mcp-client · `h-683511` — Resolved merge conflicts with main, preserving the real-cluster install kit and newer distributed testing records. **Next:** Run the real-cluster install checks when the cluster and model credentials are available (c-620510).
- **2026-11-29 08:56 MST** · codex-mcp-client · `h-c67527` — Fix web-e2e workflow validation: move runner.temp to step env; actionlint passes. **Next:** Run the corrected workflow on a pull request and verify the web-e2e job passes; prior local ImportID mutation failed as expected.
- **2026-11-29 05:36 MST** · me · `h-d73b4f` — Partial E10: expose typed code leads and anchors to the planner; end-to-end verification remains open on card c-c978e3. **Next:** Implement report reproduction lineage and run a vulnerable-app benchmark proving dispatch and a linked runtime finding; test scope and proof invariants.
- **2026-11-26 06:24 MST** · claude-code · `h-c34d7f` — E1 client-grade reporting (c-8f9cca) is complete on the backend and ready for review on ej/20261124-083744-02fa3c. **Next:** Push the branch and open a PR to tenpointdata/ARTEX. **Issues:** opened #c-fd4abc.
- **2026-11-26 06:15 MST** · claude-code · `h-da5c31` — c-cc25b6 done on ej/20261124-131958-bab22c: every Low item from the 2026-11-23 audit is fixed. **Next:** Build the Docker image from the new Dockerfile, run scripts/verify.sh --full, check the CSP and Host guard in a browser, then open a PR from ej/20261124-131958-bab22c to main and move card c-cc25b6 t…
- **2026-11-26 00:18 MST** · codex-mcp-client · `h-67308f` — Completed c-085c80 source review; DVGA ground truth v3 corrects upload side effects and limits trace disclosure to GraphQLError. **Next:** First live held-out benchmark remains c-f1518c; verify.sh requires newer Bash and writable Go cache.
- **2026-11-26 00:11 MST** · codex-mcp-client · `h-38d371` — c-f1518c remains blocked on subject and independent judge configuration. **Next:** Provide dedicated bench subject model and independent judge credentials, validate Docker Desktop target routing, run held-out suite and compare planner before/after.
- **2026-11-24 20:54 MST** · claude-code · `h-575a78` — c-81b834 (also closes card c-1a74a4): #79's SOCKS5 checkCredential looked scope tokens up only in the local registry, so remote-worker tokens got 0x01 before the remote resolver ran. **Next:** Land ej/20261124-204623-7a8920.
- **2026-11-24 20:51 MST** · claude-code · `h-8ecb71` — c-0aaa24 (in review): propose.Drafter hook (Input.Drafter, nil = fixed guidance). **Next:** Land ej/20261124-203755-708a1e.
- **2026-11-24 19:39 MST** · claude-code · `h-be59c2` — c-bd9b7a (in review on ej/20261124-191154-865292): RouteGuard in the (main) layout (route-access.ts resolver from the sidebar's need, tested) sends a role to its landing page without mounting a page it can't see; c-92bb52's useCan gating re-applied onto main'… **Next:** Land ej/20261124-191154-865292 (carries c-80fe4e and c-bd9b7a).
- **2026-11-24 19:35 MST** · claude-code · `h-8712ef` — c-936308 (in review): /system/rsi page — proposals table with newest verdict, expandable per-gate rates (with n), paired gained/lost, regressions with targets, adoption log, prompt-history link; inline Adopt (password + newest evidence_id), Reject, Roll back… **Next:** Land ej/20261124-192153-48c72c.
- **2026-11-24 19:31 MST** · claude-code · `h-8d9748` — c-c89f5b (in review): RSI Loop C proposer. **Next:** Land ej/20261124-192202-fbe9e3. **Issues:** opened #c-0aaa24, #c-4bbf29.
- **2026-11-24 19:12 MST** · claude-code · `h-43b8d4` — c-80fe4e (in review): scripts/e2e/role-probe.sh, a role probe on the integrations.sh harness. **Next:** Land c-92bb52 (ej/20261124-144553-d5978e; main still lacks it, so the probe fails widely on main). **Issues:** opened #c-bd9b7a.
- **2026-11-24 11:51 MST** · claude-code · `ej/20261124-114608-2455e2` at `c09f6e4` · `h-7774a6` — c-12df03 (in review): single-uid share walk skips unopenable entries (sockets) instead of failing start-up; egress.sh filters the MCP uid. **Next:** keep main's egress.sh when 5be8c4b merges. **Decided:** share mode never chowns by name; a bad ARTEX_EXEC_MCP_UID fails closed.
- **2026-11-24 11:13 MST** · claude-code · `ej/20261124-110652-e193a7` `0652b65`→`65420b5` (1 commit) · `h-8521a8` — c-3b9252 closed by a test and a decision, with no runtime code change: go-mitmproxy v1.9.2 never shares upstream connections across client connections in ARTEX. Added TestUpstreamConnectionsNotSharedAcrossClients (traffic/upstream_reuse_test.go). Forcing UseSeparateClient makes it fail, so it catches a regression. Added a comment at Traffic.upstreamFor that states the rule for c-5a6f96. **Next:** c-5a6f96: when adding task-scoped rules on proxy dials, return a distinct gate URL/credential per scope from upstreamFor (identifies the scope at the gate and keys go-mitmproxy's separate-client pool). **Decided:** The scope check stays at dial time, and the upstream pool is not changed. One upstream per client connection is pinned by a test. Today the proxy path carries only the global scope, so two scopes cannot meet on one upstream.
<!-- /composite:deltas -->

_(written by `merge_handoff`)_

## Updating this document

Keep the sections above in the standard form. Refresh **Current state** (dated stamp) and **Triage**
at the end of any session that changed code/state/config/plans; add or close GitHub issues and record
**Decisions** with their reason. `merge_handoff` writes the Deltas block and the one-line stamp — do
not hand-maintain a history chain in Current state.
