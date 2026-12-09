# Earlier current-state entries (through 2026-11-29)

These entries were moved from the root handoff to keep it within its size budget. They are historical snapshots; check the root handoff and linked cards for current status.

**`c-8d54d5` (review):** per-host upstream TLS trust in the capture proxy; see `docs/handoff/2026-11-24-capture-proxy-upstream-tls.md`.

**2026-11-29 — `c-f4115c` (review):** E5 artifact lifecycle gaps closed; see `docs/handoff/2026-11-24-e5-artifact-lifecycle.md`.

**2026-11-29 (merge resolution)** — Merged main into `ej/20261124-114610-cae888`; main already contains the scoped proxy and relay work, including its later distributed-worker and connection-revocation changes.

**2026-11-24 — `c-f89815` (review):** gate-off custom `http` tool dials through `dialUngated` (fresh lookup + metadata deny); see `docs/handoff/2026-11-24-http-tool-gate-off-dial.md`.

**`c-2af578` (review):** bbot tools pinned (decision and detail: `docs/handoff/2026-11-24-bbot-tool-pins.md`).
**2026-11-29 — governance UI merge reconciliation:** merged main into the E5 UI branch, retaining later governance, client console, and security changes. Web verification passed. `go test ./...` had one intermittent traffic scope recheck failure; the failing test passed three immediate reruns.

**2026-11-29 — `c-aed5fd` (review):** methodology `["none"]` = no checklist; `PATCH /api/tasks/{id}`
edits it (next planner round follows); UI: picker, overview.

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

**2026-11-24 — `c-1bbeb6` (E7, in review):** worker nodes sweep local files of retired tasks; detail in `docs/handoff/2026-11-24-current-state-archive.md`.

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

**More 2026-11-24/25 blocks** (c-da9198 on main via #80, role route guard c-bd9b7a, SOCKS5 auth fix c-831dfa, signed webhooks c-c2bdc8, the RSI proposer/drafter, the LLM sampling pin c-d73308, E9 c-f729e8 and c-4b7989, the live scope-relay harness c-517c2d, E1 reporting c-8f9cca, bbot executor home c-1229ff): `docs/handoff/2026-11-29-current-state-archive.md`.

- `c-12df03` (2026-11-24, merged onto main's restore-based `egress.sh` on 2026-11-29): the single-uid
  start-up share walk skips an entry it cannot open (a stale ssh ControlMaster socket) instead of failing
  start-up (`server/execpriv_share_unix_test.go`); `egress.sh` also jumps the MCP uid
  (`ARTEX_EXEC_MCP_UID`, default exec uid + 1) to `ARTEX_EGRESS`, and an unreadable value fails closed.

- Docker (`c-775dc2`, `c-965b0e`): data/keys/skills are named volumes; an isolation refusal exits 78 and, in
  the image, start.sh holds idle with an unhealthy `HEALTHCHECK` instead of restart-looping. Verified on
  Docker Desktop 2026-11-24; detail in `docs/handoff/2026-11-24-docker-isolation-refusal.md`.

**2026-11-29 — `c-bd9a6d` (review), merged with main:** agent-written constraints (`mainagent`) are
data-framed proposals, not authorization (`agent/constraints.go`); the overview's constraint card marks
them "Agent-proposed" with one-click Adopt (an operator edit records origin `human`). The workspace file
manager follows no symlink (`server/nofollow_root.go`), so in-root swaps into `traffic/_ca`/`_index`/`_blobs`
fail; overwrites keep owner and mode. The last `getToken()`/Bearer call sites in `web/src/lib/api/*` are
gone. This branch's `ARTEX_PROXY_AUTH` was dropped in the merge in favour of main's scope-token proxy
authentication. Accepted in SECURITY.md: pre-fix main-agent rows stored as `human`, MCP secrets in argv,
hard links in the file manager.

**2026-11-24** — `scripts/verify.sh` passes with `ARTEX_PG_DSN` set to a local Postgres 17 on macOS
(card `c-7816d0`): the gate-off lookup expectation (fixed on main in #3, by design of the egress floor),
a skip under trust auth, the 127.0.0.2 skip (also on main), and an ID-collision flake in the shared
test database. No production code changed.

