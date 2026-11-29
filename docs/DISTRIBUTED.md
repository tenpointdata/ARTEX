# Distributed intent workers (E7)

ARTEX can run intent workers on hosts other than the one serving the UI and API.
Postgres is the only thing the processes share. There are three process roles,
all the same binary:

| Role | Flag / env | Runs | Serves |
|---|---|---|---|
| `all` (default) | `-role all` | API, planners, schedulers, intent workers | UI/API on `-addr` |
| `control` | `-role control`, `ARTEX_LOCAL_WORKERS=N` (default: the `workers` setting; `0` = none) | API, planners, deadline coordinators, schedulers, notifier, capture proxy, and N local workers per task | UI/API on `-addr`, capture proxy on `-proxy` |
| `worker` | `-role worker`, `ARTEX_NODE_WORKERS=N` (default 3), `ARTEX_NODE_ID` (default: host name), `ARTEX_CONTROL_PROXY`, `ARTEX_CONTROL_API` (default: the control proxy's host on port 8787) | intent worker loops only | `GET /healthz` on `-health-addr` (default `:8790`) |

Run exactly one control node, plus any number of worker nodes. A worker node
will not claim while a live `role=all` node shares the database. A single
process (`all`) behaves exactly as before.

**Authorized use.** Worker nodes act against live targets just as the control
node does. Every guardrail described below runs on every node. Only point ARTEX
at systems you are authorized to test.

## The queue

The work queue is the intent rows already in `exploration_nodes`.

- **Claiming.** A claim is one atomic `UPDATE … state='open' → 'running'`. It
  stamps an owner, a fresh 128-bit `unclaim_token` and a lease
  (`last_heartbeat_at`).
- **Lease.** The worker renews the lease every 15 s. A lease older than 90 s
  can be taken over, by the sweep on the control node or at any node's start-up.
- **Fenced writes.** Every write that settles an intent is conditional on the
  token. A worker whose claim was taken over cannot overwrite the new claimer.
  Its next heartbeat fails and its run stops (`AbortWorkClaimLost`).
- **Owner names.** Worker loops on worker nodes are named
  `<ARTEX_NODE_ID>/work#N`, so the owner column says which host ran an intent.
  Local loops on the control node keep the `work#N` name.
- **Node registry.** Every process upserts its `worker_nodes` row every 10 s
  and is live for 45 s after (`db.NodeTTL`); a clean shutdown deletes it. A
  row silent for longer than `db.NodeRetention` (20 × NodeTTL = 15 min) is
  hidden from `GET /api/settings/nodes` and deleted by the next heartbeat of
  any node, so pods replaced by a Kubernetes rollout (node id = pod name)
  do not pile up as dead rows.

## Transcripts

A worker's conversation (`exp<E>-worker-i<I>.jsonl`) is shared through
PostgreSQL on a distributed node (`transcriptsync/`, `db/session_transcripts.go`,
migration 0031), so the node that takes over a claim, the node that reruns a
reopened intent, and the control node's human-message path
(`runDetachedIntent`) all resume from the last node's history.

- **Lease.** Before the resume reads the local file, the run acquires the
  session: it becomes the only writer (`session_transcripts.holder`) and gets
  the stored lines. If they are a prefix of the local file the local file is
  kept and its extra lines are pushed (this node was the last writer, or a
  legacy/restored file seeds the store); otherwise the local file is replaced.
- **Push.** The SDK still appends to the local file. Complete lines are pushed
  every 2 s and when the run ends. A push is conditional on the holder and the
  stored line count, so a node whose claim (and session) was taken over cannot
  add lines after the new holder's.
- **Lifetime.** Rows cascade with the exploration (task delete and archive). The
  archive gathers stored transcripts onto the control node's disk before packing;
  a restore seeds the store from the restored files.
- A single-process deployment (`role=all`) keeps local files only.

## Files

The other files a worker run writes are mirrored through PostgreSQL too
(`filesync/`, `db/task_files.go`, migration 0032, `server/run_file_share.go`),
so the archive of a task whose intents ran on worker nodes holds what a
single-process run's would:

- the intent's run directory `tasks/<T>/i<I>/` (with `cmd-output/` spills when
  agent processes keep the server's identity);
- the task's command-output spills `spill/tasks/<T>/` (when they run as the
  executor);
- the session's subagent sidechains `transcripts/exp<E>-worker-i<I>/subagents/`.

- **Push.** When an intent run ends (done, blocked, paused or killed), before
  its state settles, the node stores the regular files of those directories
  whose size or modification time changed and whose content differs (`task_files`
  plus 1 MiB chunks in `task_file_chunks`). A quiescent task therefore has its
  files stored. Symbolic links, devices and pipes are skipped, and the walk opens
  one `os.Root` per directory, so a link never leads out of the directory that
  holds it.
- **Gather.** The archive, after the transcript gather, writes the stored files
  onto the control node's disk (a local file with the stored content is kept,
  a different one replaced) and then stages them like local ones. It writes only
  paths below an intent run directory (never `main/`), the task's spill
  directory or a worker session's transcript directory, never through a link,
  and checks each file's SHA-256. A file it cannot write (a FIFO or directory
  planted at its path, a row whose content fails its digest) becomes an archive
  warning; the rest are still packed, so one bad file does not make the task
  unarchivable.
- **Hostile trees.** The executor can write in a run directory while it is
  walked. Files are opened non-blocking and must be regular once open (a FIFO
  swapped in cannot hang a push), each directory level is checked to be the one
  inspected, a file that changes between its digest and its upload is not
  stored, and names that cannot be stored (invalid UTF-8, backslashes) are
  skipped and logged. Hardlinks are read like files: rely on the kernel's
  hardlink protection (`fs.protected_hardlinks`, on by default on Linux).
- **No size cap.** Like a single-process archive, nothing limits what a run
  directory holds; a push of a large tree takes up to 2 minutes (then gives up)
  before the intent settles.
- **Union, last push wins.** Nothing is deleted from the store: a file an agent
  removed after a push is still packed, and when two nodes ran the same intent
  the later push of a path wins.
- **Lifetime.** Rows cascade with the task (delete); archiving the task drops
  them (and the task's `session_transcripts` rows) once the package is written.
  A single-process deployment (`role=all`) stores nothing.

## Identical gating

A worker node is built by the same `server.New` as the control node. It gets the
same guard hooks, tool catalog, intercept rules, LLM fallback reviewer, target
gate, executor isolation self-test and egress filter (`start.sh`/`egress.sh`).
The control node keeps some state in its own memory. For each such piece, the
table shows what the worker node reads from Postgres instead, and what happens
when that read fails.

| Decision | Single process | Worker node | Read failure |
|---|---|---|---|
| Intercept rules / enabled tools | in-memory cache, `Invalidate` on edit | every rule or tool-config write bumps `settings.intercept_rules_revision` in its own transaction (a failed bump rolls the write back); every node reloads when it changes (checked at most 1 s apart; full reload every 30 s regardless) | deny every matcher (`loadFailed`) |
| Ask approval decided by a human | in-memory channel | the waiter also polls its `intercept_pending` row every 2 s | keep waiting (a read error is not a decision) |
| Target approvals, pins, block rules, authorization artifact | read from Postgres per call | the same | as before (deny) |
| Target-gate switch | `atomic.Bool` updated by the API | read from `tasks.target_gate` on every gated call | gate **on** |
| Task pause / queued / terminal / deadline passed | in-memory flags | `GetTaskControl` before every claim and again right after it (a claim that lost the race goes back to open); pause or queued cancels running intents (polled every 2 s) | no claim; after 15 failed polls (~30 s) the node pauses the task locally |
| Timeout or budget settle | `settling` flag | `tasks.dispatch_closed='settling'`: no new claim; running intents finish under the deadline / zero-budget wrap-up | no claim |
| Delete / archive | in-memory barrier | `dispatch_closed='deleting'`, remote claims revoked; each worker node stops the task, joins its routines and then writes a `task_drain_acks` row (only while the fence stands; any fence change clears the rows); the control drain waits for an ack from every live worker node, up to 8 s (`remoteDrainAckBound`), then goes on and logs the silent nodes | no claim; no ack |
| Run budget | env `ARTEX_*_BUDGET_*`, ledger seeded from `llm_usage` | the control node publishes its budget in `settings.distributed_run_budgets`; a worker uses the last value it read, never its own env; every node syncs spend from `llm_usage` every 2 s (running intents' meters included) and the control node starts the wrap-up as soon as the synced budget cannot pay for a worker | no claim until a budget was read |
| Noise governor | one governor | each live node runs `egress.Share(profile, liveNodes)`; the profile follows `settings.noise_profile` | keep the current governor |
| Capture switch, global proxy, web search (backend, keys, proxy) | in memory, set by the API | `followAgentSettings` (`server/worker_node_settings.go`) compares the values every poll, so an unannounced change is followed too; a change blocks claims for that poll and rebuilds the task agents on the new path | no claim |
| LLM profiles and config (profile save/activate/delete, `/api/llm`, retry policy, failover switches, agent profile bindings) | in memory, rebuilt by the API handler | every change bumps `settings.llm_config_revision`; a worker node follows it every poll in the same `followAgentSettings`, drops its provider caches and re-applies the active profile, so its next intent runs on the new config; a running intent keeps its bundle | keep the current agents |
| LLM recording switch | in memory, set by the API | compared every poll with the capture/proxy/web search values; no rebuild needed (c-6bcdd3) | keep the current value, no claim |
| An agent's saved settings (max turns, run seconds, web search flag: `PUT /api/agents/{key}/config`) | read when a task's agents are built | the save bumps `settings.agent_config_revision`; a worker node follows it every poll and drops its task agents, so its next claim builds them from the saved row (c-6bcdd3) | no claim |
| Claim lease | renewed every 15 s, lost on rejection | also cancelled after 60 s without a successful renewal, before another node may take it over at 90 s | run cancelled |
| Control node alive | n/a | a worker claims only while a live `control` node is in `worker_nodes` (planner, deadline coordinator and settle run there) | no claim |
| kill_work / steer_work / work pause and cancel | in-memory work map | `work_signals`, consumed by the node holding the claim (polled every 2 s); work pause/cancel waits until the intent leaves `running` | signal stays queued |
| Settle drain | local in-flight count | plus live remote claims (`LiveRemoteRunningIntents`); when the grace expires, remote claims are revoked | counted as running |

Everything else an agent is built from is read from Postgres per run or per
call, on every node alike, so nothing has to be followed: agent prompts and
wrap-up prompts, the tools table (bindings, enabled flags, descriptions),
custom tools, MCP servers and their per-agent visibility, agent skill
visibility, constraint injection switches, noa compaction, the LLM pool
switches, the worker count, the task concurrency cap, the Python interpreter
and the finding-traffic binding switch. Rewrite rules, tamper hooks and the
browser MCP's proxy wiring belong to the recording proxy, which runs only on
the control node. The audit behind this list (every `applyLLM` caller and
every setting read only in `NewManager`) is card c-6bcdd3; what a worker node
cannot follow is under Limits.

Two signals flow from worker nodes back to the control node:

- **Planner wake-ups.** The control node polls for intents settled by worker
  nodes and calls `NotifyDone`, so the planner wakes as it does for a local
  worker.
- **Live activity.** Worker-node activity rows are relayed onto the control
  node's live event stream (SSE).

Both are polled every 2 s.

## Proxy path

Worker-node tool traffic goes through the control node's recording proxy. That
proxy records the traffic into the capture store, applies the upstream gate and
the task's TargetScope, and paces the traffic.

- **Scope tokens.** A worker node mints its own scope token per task. Postgres
  stores only the token's SHA-256 (`proxy_scope_tokens`). The control proxy
  resolves the presented token to the task it has loaded, and applies that
  task's scope exactly as it does for a local token. Deleting the task drops
  the tokens and closes their connections.
- **Clients without a token.** A client that presents no token from a
  non-loopback address is refused, so the proxy is never an open proxy. This
  holds in every role, also for a single node started with
  `ARTEX_PROXY_ALLOW_NONLOOPBACK=1`. `ARTEX_PROXY_ALLOW_UNSCOPED_REMOTE=1` is
  the explicit opt-out (remote manual capture on the global rules only); it is
  ignored on a control node.
- **Browser MCP on a worker node.** The shared MCP row names the control node's
  loopback proxy. Each spawn on a worker replaces it with a loopback credential
  relay (`traffic.StartCredentialRelay`) that forwards to `ARTEX_CONTROL_PROXY`
  with the run's scope token as `Proxy-Authorization`, which Chromium cannot
  send itself, and points `NODE_EXTRA_CA_CERTS` at the fetched control CA. A
  run without a task scope gets a relay whose dials are refused.
- **Finding wake-ups.** The control node pages the task's finding nodes every
  poll and wakes the planner for those a worker node wrote, as a local
  `report_finding` does.
- **CA certificate.** The control node publishes its CA certificate (the public
  cert only) for worker nodes to install for their agent processes.

## Evidence on worker nodes

The capture store (the control node's local index of recorded exchanges) and
the evidence blob directory live on the control node. A worker node's agents
reach them through a **node RPC** on the control API,
`POST /api/node/rpc/{op}` (`server/node_rpc.go`):

| Op | Worker-node caller | Runs on the control node |
|---|---|---|
| `tool` | `traffic_search`, `traffic_get`, `traffic_blob`, `traffic_messages` | the capture store's own tool (only those names) |
| `fact` | fact provenance (a fact quoting a captured response is labelled `target_response`) | `ResponseContaining` |
| `record` | `report_finding` with `traffic_refs` | `evidence.Store.Record`: the snapshot bodies are written to the control node's evidence directory |
| `bind` | `bind_finding_traffic` | `evidence.Store.Bind` |
| `exists` | `prove_goal`'s check that a bound exchange is still captured | `TrafficExists` |
| `preview` | `get_finding_traffic` reading a bound body | the same read as on a single process |
| `assess` | `update_finding_report`'s S1 quote check | the same assessment, against the bodies on the control node |

- **Same checks, same place.** The worker node runs every agent-side check
  before the call, as a single process does: the agent traffic-binding
  setting, finding access and provenance, ref normalisation. The control node
  runs the evidence code unchanged. A finding without `traffic_refs` is
  recorded on the worker node directly.
- **Authentication.** Each request carries an HMAC-SHA256 under a sub-key of
  `ARTEX_SECRET_KEY` (`db.NodeRPCKey`), over the method, path, node id,
  timestamp, nonce and body hash. Every node holds that key (start-up refuses a
  key that does not open the shared data), and agent processes never see it.
  The per-task scope token is not used here, because it rides in the agents'
  proxy URL. The control node refuses a wrong signature, a timestamp more than
  60 s off, and a replayed nonce. The route exists only on `role=control`; it
  is outside the user-session check and is its own authentication.
- **Failures fail closed.** An unreachable control node makes the tool call or
  the `record`/`bind` fail with an error the agent sees (the finding is not
  recorded without its proof), and makes `assess` return `not_assessed`, never
  a verdict.
- **Signed replies.** Every reply carries an HMAC under the same key, bound to
  the request's nonce and the status. The worker drops a reply that is unsigned
  or signed for another request, so nothing on the path can inject a
  `verified` assessment or a fake binding.
- **Agent processes and the key.** `ARTEX_SECRET_KEY` is scrubbed from the
  environment, and the server re-executes with a sealed environment
  (`server/envseal.go`), so `/proc/<pid>/environ` does not show it. Agent
  processes run as per-task uids, which cannot read the server's key file.
  Anyone holding the key can already decrypt every stored secret, so the RPC
  does not re-run the agent-side checks on the control node.
- **Transport.** See "Transport" below: the node RPC runs over TLS with the
  control API's CA pinned by default.

## Local files on worker nodes

A run leaves files on the node that ran it: the task's run directory
(`tasks/<T>/`), its command-output spill directory (`spill/tasks/<T>/`) and the
exploration's transcripts and sidechains (`transcripts/exp<E>-…`). Deleting or
archiving a task removes these only on the node that runs the delete or
archive (the control node), together with the shared copies in PostgreSQL.

Each worker node sweeps its own copies (`server/worker_node_sweep.go`):

- **When.** On the dispatch loop's first pass at start-up, then every 10
  minutes (`taskFileSweepInterval`).
- **What.** It lists the task ids under `tasks/` and `spill/tasks/` and the
  exploration ids under `transcripts/`, and asks the database which are
  retired (`db.RetiredTasks`). A task is retired when no row with its id has
  both `deleted_at` and `archived_at` NULL (deleted, archived, or gone). An
  exploration is retired when no live task uses it and either a retired task
  row names it or its row is gone. An exploration no task has named is kept.
  Names of any other form are ignored.
- **Never a live run.** The sweep runs on the dispatch goroutine, so no worker
  loop starts while it decides. It skips a task whose loops still run on the
  node (a retired task is stopped by the next dispatch pass and swept on a
  later one). If a running task's exploration is unknown, it removes no
  transcripts in that pass.
- **Fail closed.** A database read error removes nothing. Paths are renamed
  into `.delete-staging/sweep-*` first and then removed, as a delete does.
- **Restore.** The archive holds the control node's files and the shared
  PostgreSQL copies, never a worker's local copies, so the sweep removes
  nothing a restore needs. A restored task comes back on the control node.

## Transport

Worker nodes make two kinds of connection to the control node:

| Connection | Carries | Default protection |
| --- | --- | --- |
| Control API (`ARTEX_CONTROL_API`), node RPC | `tool`/`preview` payloads with captured target traffic (session cookies, credentials), findings | **TLS, CA pinned** (Helm and compose), plus the HMAC on every request and reply |
| Recording proxy (`ARTEX_CONTROL_PROXY`) | the agents' target traffic and the per-task scope token | **TLS, CA pinned** (Helm and compose): a loopback relay on the worker dials the proxy's TLS front |

- **Control side.** The control node serves its API over TLS when
  `ARTEX_TLS_CERT`/`ARTEX_TLS_KEY` (or `-tls-cert`/`-tls-key`) are set. It
  rereads the pair when either file changes (checked at most every 30 s), so a
  renewed certificate (cert-manager, a rotated Secret) is served without a
  restart. A renewal that fails to load keeps the last good pair and logs.
- **Worker side.** `ARTEX_CONTROL_CA` names a PEM file holding the CA that
  signed the control API certificate. With it the worker accepts only
  `https://` and trusts only that CA, never the system roots, so a publicly
  valid certificate for the same name does not pass. The file must hold CA
  certificates only (a private key block is refused). When `ARTEX_CONTROL_API`
  is empty, it is derived from the proxy host as `https://<host>:8787` if a CA
  is pinned, else `http://`. Without a CA an `https://` API is checked against
  the system roots. A plain `http://` API still works (compatibility), but the
  worker logs a WARNING at start-up. The worker reads the CA once at start-up,
  so restart the workers after a CA change.
- **Helm.** `controlTLS.enabled` (default `true`) with `controlTLS.source`:
  `generate` (the chart makes a private CA and certificate once and keeps them
  through `lookup`, which is not available under `helm template`/GitOps),
  `secret` (`controlTLS.existingSecret` with `tls.crt`, `tls.key` and the CA
  under `controlTLS.caKey`), or `certManager` (a `Certificate` from
  `controlTLS.certManager.issuerRef`, which must be a CA-type issuer so the
  Secret's `ca.crt` is the signing CA). The certificate covers
  `<release>-control[.<ns>[.svc[.cluster.local]]]`, `localhost`, `127.0.0.1`
  and `controlTLS.extraDnsNames`. Worker pods mount only the CA key of that
  Secret, never the control key. Probes use HTTPS, the Service port has
  `appProtocol: https`, and the Ingress gets
  `nginx.ingress.kubernetes.io/backend-protocol: HTTPS` (other controllers
  need their own backend-TLS setting).
- **Compose.** `docker-compose.distributed.yml` runs `artex node-tls` once
  (`artex-tls-init`), which writes the control pair to the `artex-tls` volume
  (mounted on the control node only) and `ca.crt` to `artex-control-ca`
  (mounted on the workers). The UI is then `https://localhost:8787`.
- **`artex node-tls`.** `artex node-tls -dir D [-ca-dir C] -names a,b -ips
  10.0.0.5 [-days N]` makes a fresh CA and a server certificate for those names
  (ECDSA P-256) and writes `D/tls.crt`, `D/tls.key` (0600) and `C/ca.crt`. The
  CA key is discarded, so nothing else can be signed with it. Existing files
  are kept, so it is safe to run on every start. To renew, delete the files,
  rerun the command and restart the workers.
- **The proxy hop (c-677166).** Agent tools (curl, nuclei, sqlmap,
  Playwright) speak to their proxy as an ordinary plain-HTTP proxy, and most
  cannot use a TLS proxy, so the TLS runs between two relays:
  - *Control side:* `-proxy-tls <addr>` (`ARTEX_PROXY_TLS_ADDR`) serves the
    recording proxy's TLS front with the control API's certificate
    (`-tls-cert`/`-tls-key`, reloaded the same way). It terminates TLS and
    hands each connection to the proxy over loopback, marked as a remote
    client: the proxy still refuses a client without an active scope token,
    although the bytes reach it from loopback. Starting the front turns
    `RequireScopeForRemoteClients` on.
  - *Worker side:* when `ARTEX_CONTROL_PROXY` is `https://host:port`, the
    worker starts a loopback relay (`127.0.0.1:<free port>`) that dials it over
    TLS, trusting only `ARTEX_CONTROL_CA` (else the system roots) and checking
    the certificate against `ARTEX_CONTROL_PROXY_TLS_NAME` (default: the URL's
    host). The agents' proxy URL is `http://artex-scope:<token>@127.0.0.1:<port>`;
    the relay adds and checks nothing, so the scope decision stays on the
    control node. A dial failure (wrong CA, wrong name) is logged at most once
    a minute and the agent's request fails; nothing falls back to clear text.
  - *Plain HTTP:* an `http://` `ARTEX_CONTROL_PROXY` still works, with a
    WARNING at start-up: plain-HTTP target traffic and the token then cross the
    network in clear text (HTTPS targets stay TLS inside `CONNECT`).
  - *Helm:* with `controlTLS.enabled` the plain proxy binds `127.0.0.1:8788`
    (the control node's own agents), the front listens on
    `control.proxyTLSPort` (8789), and the ClusterIP Service
    `<release>-control-proxy` exposes only that port. Workers get
    `ARTEX_CONTROL_PROXY=https://<release>-control-proxy:8789` and
    `ARTEX_CONTROL_PROXY_TLS_NAME=<release>-control`, a name every
    `controlTLS.source` certificate already covers, so no certificate needs
    reissuing. `networkPolicy.enabled` admits only worker pods to the port.
  - *Compose:* the control node runs `-proxy-tls :8789`; workers use
    `https://artex:8789` (the certificate names `artex`). The plain proxy keeps
    `0.0.0.0:8788` so the base file's host port `127.0.0.1:8788` still reaches
    it; it refuses token-less remote clients.
  - *Egress floors:* a worker's agents now dial `127.0.0.1:<relay port>`
    rather than the control host, so a host egress filter must allow the
    agent identity to reach loopback (it already must for a single-process
    deployment's proxy).

## Deploying

- **Helm.** The chart is in `deploy/helm/artex` (see its README). It runs one
  control Deployment (`ARTEX_LOCAL_WORKERS=0`) and a worker Deployment. The
  workers have required pod anti-affinity on `kubernetes.io/hostname`, so two
  workers always land on separate hosts.
- **Shared configuration.** All nodes share one Secret (`ARTEX_SECRET_KEY`,
  database password, LLM keys) and one ConfigMap.
- **Rendering offline.** When rendering with `helm template` or GitOps, set
  `secretKey.existingSecret`. `lookup` cannot keep a generated key across
  renders.
- **Separate hosts by hand.** Run the control node with
  `-role control -proxy 127.0.0.1:8788 -proxy-tls :8789`. On each other host, run
  `-role worker -health-addr :8790` with the same database environment,
  `ARTEX_SECRET_KEY`, LLM configuration, `ARTEX_CONTROL_PROXY=https://<control>:8789`,
  `ARTEX_CONTROL_API=https://<control>:<api port>` and `ARTEX_CONTROL_CA`.
  Make the files with `artex node-tls -dir tls -names <control host> -ips
  <control ip>`, start the control node with `ARTEX_TLS_CERT=tls/tls.crt
  ARTEX_TLS_KEY=tls/tls.key`, and copy only `tls/ca.crt` to the workers.
  Worker nodes must reach the control API as well as the proxy's TLS front.

## Limits

These are known and carded on the ARTEX board:

- **Only worker sessions are shared.** Planner, main-agent, chat and side
  question sessions run on the control node and stay on its disk. A worker
  session's run directory, spills and sidechains are mirrored for the archive
  (see "Files") but not pulled back before a run: an intent rerun on another
  node starts in an empty (or that node's stale) run directory, and its tools
  do not see the files the previous node wrote.
- **Files are pushed when a run ends.** A node that dies mid-run loses that
  run's new files; its transcript is pushed every 2 s instead.
- **A crash loses up to 2 s of transcript.** Lines a node wrote but had not
  pushed when it died are gone; the next node resumes from the last pushed line.
- **`egress.Share` floors in-flight limits at 1 per node.** With N nodes, up to
  max(limit, N) requests to one host can be in flight at once. The request rate
  is divided exactly. A DB-backed per-host slot was decided against (HANDOFF
  Decisions, c-18f7a8); `egress/share_bound_test.go` pins the bound.
- **Agent egress inside a cluster is denied by name, re-resolved.** The chart
  default (`egress.denyClusterServices`) denies agent processes the PostgreSQL
  host, the control API Service and the API port on the control pod IP. Each
  pod re-resolves the names every `egress.refreshSeconds` (10 s) and rewrites
  its chain when an answer changes, so a rescheduled database pod is denied
  at its new IP without a restart. Until then (at most about the interval plus
  the DNS cache TTL) the new IP is reachable; `egress.clusterCIDRs` leaves no
  such window (see the chart README). Outside Kubernetes, use
  `ARTEX_EGRESS_DENY` / `ARTEX_EGRESS_DENY_HOSTS`.
- **The capture-store tools need the control node.** On a worker node they
  are calls to the control node (see "Evidence on worker nodes"). While it is
  down they fail, and so does a finding that carries traffic refs.
- **The compose overlay changes how the host reaches the capture proxy.** The
  overlay binds the control proxy to `0.0.0.0` inside the container. A
  host-side client (for example the browser extension through the published
  `127.0.0.1:8788`) then arrives from the Docker gateway address and is
  refused without a scope token.
- **A worker node needs the control node to start first.** It exits at start
  (and is restarted) until it can read the control node's published CA
  certificate. It claims nothing until a control node has published its run
  budget.
- **Skills are files on each node's disk.** A worker node loads the skills an
  agent may see from its own skill directory; the database holds only which
  skills each agent may see. A skill created or edited on the control node
  does not exist on a worker node until the same files are there (a shared
  volume, or the same image). A skill missing on the worker is left out of
  the agent's tool list for that run; nothing fails.
- **Configuration from the environment and the config file stays per
  node.** An LLM provider from the environment (used only when no profile is
  active), `task_user_agents` from the config file and the archive store are
  read once at start; `ARTEX_RSI_LESSONS` is read from the environment on
  each use. Each node reads its own. Set them alike on every node, and restart
  a node after changing the ones read at start.
- **The lesson block is chosen when a task's bundle is built.** A changed
  bench lesson pin (`PUT /api/rsi/bench-lessons`) reaches a task when its
  bundle is next rebuilt, on the control node as on a worker node.

## Recorded install (2026-11-24, kind, 3 nodes)

The chart was installed on a kind v0.30 cluster (Kubernetes 1.34, one
control-plane node and two worker nodes) with the fixtures in `deploy/lab/`
(an LLM stub instead of a model, Juice Shop as the lab target). The checks ran
first on the E7 branch and again, all passing, on that work merged with `main`
(#46), which includes the default `controlTLS` (generated CA). Workers reached
`https://artex-control:8787` with `ARTEX_CONTROL_CA` pinned and logged no
plain-HTTP warning.

The real-cluster run (separate hosts, real CNI, storage, LLM key and Ingress
TLS) is still to do: `deploy/lab/README.md` "Real cluster" has the values
file and `scripts/k8s-install-checks.sh`, which prints this table.

| Check | Result |
|---|---|
| Pods on separate hosts | worker pods on `artex-e7-worker` and `artex-e7-worker2` (required anti-affinity); control on `artex-e7-worker2` |
| `GET /api/settings/nodes` | control + 2 workers `live: true` (rows of replaced pods stay, `live: false`) |
| Isolation self-test | failed on the 0777 volume roots until the binary tightened them (`tightenVolumeRoot`); passes on control and both workers |
| Capability set | `CHOWN,SETUID,SETGID,DAC_OVERRIDE,FOWNER` + `NET_ADMIN` suffices: the executor drop works and `egress.sh` installs IPv4 and IPv6 rules. No change needed |
| Task run | 6 intents, owners `artex-worker-…-f84dj/work#1..3` and `artex-worker-…-hskhh/work#1..3`; the planner woke on the worker-settled intents and met the goal |
| Traffic | 12 `GET /rest/products/search` exchanges (two runs) recorded on the control node through its proxy, after capture was turned on at runtime |
| Agent egress (`scripts/k8s-egress-probe.sh`) | executor refused PostgreSQL (Service and pod IP) and the control API, reaches the control proxy and the target; root reaches PostgreSQL. Same with `egress.clusterCIDRs` set to the pod and Service CIDRs |
| Rolling upgrade | deadlocked with the default surge (a surge pod has no free host); `worker.updateStrategy` now defaults to `maxSurge: 0` |

Defects found and fixed on the way: the volume-root modes above; worker nodes
reading traffic capture only at start (now compared every poll); the
planner never waking when a fresh task's first settle poll was empty
(`settleCursor`); a 0-byte `jwt.key` left by a pod killed mid-write (the key is
now created atomically); `clusterCIDRs` taking DNS from agents (port 53 to the
resolvers is now allowed first); Service-link env (`ARTEX_CONTROL_PORT`,
`ARTEX_CONTROL_SERVICE_HOST`, …) injected into ARTEX's own env namespace
(pods now set `enableServiceLinks: false`).
