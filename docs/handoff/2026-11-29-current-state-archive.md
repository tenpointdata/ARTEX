# Current state archive (moved from HANDOFF.md on 2026-11-29)

These blocks were cut from HANDOFF.md's Current state to stay under its size budget. Each is as it read when moved.

**2026-11-25 — E2 ticket sync lock/cursor/background (`c-da9198`) is on main via #80** (the c-c2bdc8 webhook
branch carried the cherry-pick of `0f8cd35f`); card `c-2e4034` added only
`TestTicketSyncDefaultCapLoopsToCompletion` (151 links: sync while `more` reconciles each link once in 2
calls, the UI Sync loop's contract). `ticketSyncRunner` starts on the control node only (`!worker` block
in server.go). The UI half (`c-224317`: interval field, Sync loops while `more`, 409 = "already running") has
landed too (see the 2026-11-29 entry above).

**2026-11-24 — Role route guard + c-92bb52 gates (`c-bd9b7a`, in review on `ej/20261124-191154-865292`).**
`scripts/e2e/role-probe.sh` now **passes for reviewer, operator and client_read** (no /api >= 400, no
request needing a missing permission). The probe itself (`c-80fe4e`) is on this branch too.
- `RouteGuard` (`web/src/app/(main)/_components/route-guard.tsx`, pure resolver `web/src/lib/route-access.ts`
  + `route-access.test.mjs`) takes a path's permission from the sidebar's `need` (detail pages inherit their
  parent; uncovered paths need read) and sends a role lacking it to `landingPath` without mounting the page.
- c-92bb52's gating (`ej/20261124-144553-d5978e`) could not be git-merged: its one commit both gated and split
  files, conflicting with main's E9 split in ~40 files. Its intent was **re-applied onto main's files** here, so
  this branch supersedes it: **do not land `ej/20261124-144553-d5978e`.** Not ported: its `errorText(e)` swaps.
- Beyond the branch: task Overview `TokensCard` (`/api/llm/records/by-model`) needs operate; integrations page
  (tracker create/edit/enable/delete admin, sync operate) and tracker reads on findings pages skipped for client_read.
- Run the probe with spare ports when another harness is up: `ARTEX_E2E_API_PORT=38787 ARTEX_E2E_UI_PORT=35173
  ARTEX_E2E_PG_PORT=46432 ARTEX_E2E_PROXY_PORT=38788 scripts/e2e/role-probe.sh`.
- Findings are in `docs/handoff/2026-11-24-role-probe-findings.md`.
- `integrations.sh` now runs the backend from its work dir (it used to write `jwt.key`/`secret.key` into the
  caller's cwd) and takes `ARTEX_E2E_PROXY_PORT`.

**2026-11-24 — SOCKS5 auth regression after #79 fixed (`c-831dfa`).** `checkCredential` looked up a
scope-token password in the local registry only, so worker-minted tokens that the remote resolver holds got
RFC 1929 0x01. It now uses `Traffic.resolveScope` (local, then remote). `TestSOCKS5RemoteScope` now expects
#79's refusal stage: unknown or ended tokens get 0x01 at auth, and the bare pace marker passes open-mode auth
and then gets 0x02 at CONNECT. `TestManagerSOCKS5UDP…` was failing only because 127.0.0.2 can't be bound on
macOS. It now skips there and passes on Linux with real PG (golang:1.26.11-bookworm, private Docker network).
`scripts/verify.sh` Go steps pass. Its web i18n step fails on #80's strings (`c-be8a4f`).
`c-1a74a4` was the same fix made in parallel; its merge kept main's code and added one assertion (an
unresolvable worker token as `egress.ScopeUser` gets 0x01).

**2026-11-24 — E2 push updates via signed webhooks (`c-c2bdc8`; in review on `ej/20261124-191156-37e38c`).**
This branch also carries the c-da9198 commit (per-tracker advisory lock, capped sync cursor, background
sync; cherry-picked from `ej/20261124-135159-6d9961`, which main did not have yet), because the webhook
runs under that lock. `POST /api/hooks/trackers/{id}` (`server/ticket_webhook.go`) is exempt from
`requireAuth` and authenticated by an HMAC-SHA256 of the body under the tracker's optional
`webhook_secret` (sealed in the tracker config, masked, scrubbed; ≥16 chars). GitHub: `X-Hub-Signature-256`,
`issues` events, repo must match. Jira Cloud: `X-Hub-Signature` (admin webhook with secret), project must
match. The payload only names the ticket; `ticketSyncer.sync` reads the state from the tracker API under the
lock (busy → 202 `deferred`). Uniform 401, 1 MiB, 4 in flight, 10-min delivery-id window, `ticket.webhook`
audit entries. A destination change re-asks only the outbound credentials (`ticketing.OutboundSecretKeys`).
The tracker sheet has a Webhook secret field and shows the URL. Docs: `docs/integrations.md`. No migration.
Verified against a throwaway Postgres 18: `TestGitHubWebhookClosesFinding`, `TestGitHubWebhookRejectsBadSignature`,
`TestWebhookNeedsConfiguredSecret`, `TestWebhookDeferredWhileTrackerLocked` (held lock → 202 `deferred`, finding
unchanged, redelivery of the same id then processed), the ticketing webhook unit tests, all existing E2 ticket tests, web
`test:integrations`. An independent security review found no bypass or leak; its slowloris, timing, dedup-order
and id-length findings are fixed (10 s read deadline, every refusal hashes the body). `scripts/verify.sh`:
only the two known environment failures (`TestConnectWithoutPasswordRealPG` on a trust-auth Postgres,
`TestManagerSOCKS5UDPOptInAndAssetBlockRuleDropsDatagram` without 127.0.0.2) (`TestSOCKS5RemoteScope`, then
also failing on main, is fixed by `c-831dfa`). Not verified: a live
GitHub/Jira delivery (needs a publicly reachable instance), the sheet in a browser.

**2026-11-24 — RSI proposer (`c-c89f5b`, on main via #77) + model drafter (`c-0aaa24`, in review on
`ej/20261124-203755-708a1e`).** `cmd/artex-rsi-propose`
(core `rsi/propose`) drafts goals/planner/worker body edits from closed tasks when a rule's signal holds
on ≥2 tasks across ≥2 scopes, inside the round budget; `--draft-model` (off by default) lets a model
rewrite the body through the same checks; the drafter must not be the judge. `verify.sh` there fails only
on `TestSOCKS5RemoteScope` (since fixed, `c-831dfa`) and the web i18n check (`c-be8a4f`). Detail:
`docs/handoff/2026-11-24-e3-rsi-loops.md`. Not checked: a real instance (`c-4bbf29`).

**2026-11-24 — LLM sampling pin (`c-d73308`, E8; on main via #69).** Migration 0028 adds nullable
`llm_profiles.sampling_seed`/`sampling_temperature`; `agent/sampling.go` splices them into the wire body
(seed on openai/ollama only; temperature only where the caller set none). Suite stamps `llm_sampling`.
Verified against a real PostgreSQL: `db` package all green (incl. `TestProfileSamplingRoundTrip`),
`server/llm_sampling_api_test.go` (POST/GET, 400 on seed for anthropic/openai-responses and on temperature
outside 0..2). Not done: a live run against a real provider (folds into `c-f1518c`).

**2026-11-24 — E9 follow-up `c-f729e8` (in review) on `ej/20261124-175807-17ca91`, which merges the
c-45c921 branch (`ej/20261124-170157-3aeba5`, carrying E9), so landing it lands both.** `lib/triage.ts` takes
a verdict set (`TriageVerdict<S>`, `APPROVAL_VERDICTS`); the key binding is the shared
`web/src/hooks/use-triage-keys.ts`. The interception approval queue (`components/approval-records/table.tsx`)
answers to A (allow) / D (deny) on the open request, then opens the next; J/K/Esc navigate. Keys send the same
single `interceptDecide` the buttons send, through the same lock; the gate is unchanged. The findings "By task"
view advances past the end of a group's page (`triageNextPage`/`firstNewKey`, `advanceGroup` in the findings
page). `npx biome check src` reports 0 errors (149 warnings and 692 infos remain). Verified: triage unit tests,
`scripts/verify.sh`, and a browser e2e on a throwaway stack,
`ARTEX_E2E_SCENARIO=triage-e2e.js scripts/e2e/integrations.sh` (16/16 PASS).

**2026-11-24 (c-4b7989, E9 follow-up)** — Traffic bulk bar acts on exactly the selected exchanges:
`POST /api/traffic/bulk-delete` and `POST /api/traffic/bulk-export` (`{"ids": [...]}`, max 5,000; RBAC
`operate`; audited as `traffic.bulk_delete` / `traffic.bulk_export`). Store: `traffic.DeleteIDs` and
`PageQuery.IDs` (`traffic/bulk_ids.go`). UI: "Export selected as HAR" and "Delete selected" (confirm) beside
"Delete targets of selection". Documented in `docs/traffic-har.md`. Tested in `traffic/bulk_ids_test.go` and
`server/traffic_bulk_test.go` (PG). On macOS, `TestManagerSOCKS5UDPOptInAndAssetBlockRuleDropsDatagram`
fails because it binds 127.0.0.2; that is environmental, not this change.

**2026-11-24: live scope-relay harness (card `c-517c2d`, still open).** c-15b39d and c-a1c0fc are on
main (squash-merged as PR #22). `scripts/live-scope-check/run.sh` overlays `docker-compose.bench.yml` as
compose project `artex-verify` (UI on 127.0.0.1:18797, own Postgres and volumes) and adds two nginx
targets on that network: `in-scope.verify.test`, whose page embeds and links the other host, and
`excluded.verify.test`. Over the API it initialises the admin, turns capture on, enables the seeded
`browser` MCP and makes it visible to the worker. It then creates a task with `target_gate:true` and a
task block rule for the excluded host, allows gate requests only for the in-scope host, and asserts
three things: in-scope exchanges are recorded, the excluded host has none, and a proxy refusal log line
or a denied gate row exists. Verified on an image built from `ee33ec1` (Docker Desktop arm64): the setup
phase passes, the MCP args carry `--proxy-server http://127.0.0.1:8788`, and both targets answer 200
to the executor uid (so a refusal can only come from the gate). **Not run:** the task phase, because no
LLM key was available. The task-phase API calls (task create, pending decide, traffic host filter,
`/api/intercept/task/{id}`) were taken from the code and not exercised.

**2026-11-24 — E7 TLS proxy hop checked on kind with an agent-driven task (`c-67993f`, done).** 3-node kind
cluster, chart with `controlTLS` on and `networkPolicy.enabled=true`, stub LLM (`deploy/lab/llmstub`), image from
a throwaway merge of the c-677166 and c-6bcdd3 branches (not committed; c-677166 has since landed on main). Two tasks ran 6 intents each, split across
both worker hosts, and 12 exchanges were recorded on the control node. `remoteTaskProxy` registered one
`proxy_scope_tokens` row per worker node at task start and removed it at task end; nothing was inserted by hand.
Host-netns `tcpdump` on both nodes: every worker→`artex-control-proxy:8789` connection is TLS 1.3 (SNI
`artex-control`), with no HTTP, path, target name or `Proxy-Authorization` in the payload, and nothing on 8788
leaves the control pod. NetworkPolicy: worker pods connect to 8789; stray pods in `artex` and `lab` time out (and
connect once the policy is off). Merging the two branches conflicts in `traffic/scope_relay.go` (two parallel
relay-helper extractions), card `c-ccc7a8`. Detail: `docs/handoff/2026-11-24-e7-tls-hop-kind.md`.

**2026-11-24 — bbot as the executor (`c-1229ff`, fixed).** `/usr/local/bin/bbot` now seeds `$HOME` from a
read-only snapshot of root's bbot home (`docker/bbot-home.sh`; see CHANGELOG), so agent scans find the tools and
never run ansible-galaxy. Verified as a layer on `artex:verify` (arm64, no network); full image not rebuilt.

**2026-11-26 — E1 client-grade reporting (`c-8f9cca`) in review on `ej/20261124-083744-02fa3c`** (merged
with main at `5dc41016`; `scripts/verify.sh` passes in full against a throwaway Postgres with password auth).
`vulnmeta/` is a dependency-free typed classification (CVSS v4.0 vector → server-computed score/rating, EPSS,
remediation, framework tags CWE / OWASP ASVS / WSTG / MITRE ATT&CK) with a `Patch` type. Migration
**0029_finding_classification.sql** (renumbered from 0017 because main applied 0018–0028) adds the columns;
`db.SetFindingClassification` writes them. `PATCH /api/exploration/findings/{id}` accepts
`cvss_vector`/`epss`/`remediation`/`framework_tags` (review; a bad vector rejects the whole request);
`FindingDTO` carries them flattened. `report/`: per-finding classification bullets + remediation section,
an executive summary (overall risk, severity table, verified/scored counts, remediation gap, most urgent,
framework mapping), CSV columns (before E10's lane columns), and a branded self-contained HTML export
(`export?format=html&client=&title=`, branding in `GET|PUT /api/settings/report-branding`, admin). The
executive summary keeps E10 imported scanner claims out of "confirmed", and the branded HTML carries the same
proof cues as the Markdown export (source, PoE, bound traffic, attestations, stale-report warning). **No web UI yet:** card `c-fd4abc`.
Codex fork `h-fa8762` stalled mid-cherry-pick of the same commits in worktree `ej-20261126-000744-c98c03`
(untouched since 00:08); this branch supersedes it — discard that worktree, do not land it.
