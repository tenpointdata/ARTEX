# Agent egress floor (c-b73542, c-02e554, c-7e0087)

Moved out of HANDOFF.md Current state on 2026-11-29 when c-7e0087's branch merged onto main. Newest first. The design and residuals are in SECURITY.md, "Agent egress floor".

**2026-11-24: one egress floor per server (card `c-7e0087`, in review).** Builds on `c-02e554` (this
branch merges its unmerged branch `ej/20261124-122709-d136a7`, which carries `c-b73542`). The chain is now
`ARTEX_AGENT_FLOOR_<exec uid>` and the jump tag `artex-floor-<exec uid>` (`egressFloorChain(p)` in
`server/egress_floor.go`; 28 characters at most for any uid). A server only touches jumps to its own chain.
`ownerfw.Rules.PeerPrefix` (here `ARTEX_AGENT_FLOOR`) lets jumps to other servers' chains, and to the legacy
shared chain, sit above ours without counting as drift, so two running floors do not re-apply every 60 s.
A start removes the legacy `ARTEX_AGENT_FLOOR` chain per family once its own floor is in force there
(`legacyEgressFloorChain`, dropped next release: card `c-8b8c4a`). Filter off removes our chain plus the legacy one. With
no privilege drop, only the legacy one goes, because there is no uid to name ours. New root test
`TestAgentEgressFloorTwoServersAsRoot` covers two exec uids. It checks b's executor after every iptables call
made for a: a's restart, a flushed chain and a deleted jump re-applied, and a with the filter off. It also
checks that neither floor drifts while the other's jumps sit above it. It passes as root with NET_ADMIN on the
nf_tables and legacy backends. A shared-chain mutation and a no-peer-prefix mutation each fail it.

**2026-11-24: agent egress floor kept in force (card `c-02e554`, in review).** Builds on `c-b73542`
(this branch merges its unmerged branch `ej/20261124-113533-f16c00`). `ownerfw.Keeper` installs a family in
one `iptables-restore -w --noflush` transaction: the chain is rebuilt and every OUTPUT jump to it is
replaced by tagged (`-m comment --comment artex-floor`) jumps at the top of OUTPUT. A restart has no
empty-chain window, and jumps for an old uid range or MCP uid are removed. `AgentEgressFloor.Watch`
(`server/egress_floor_keep.go`, started in `cmd/artex/main.go`) checks every 60 s that `-S ARTEX_AGENT_FLOOR`
matches the post-install snapshot and that OUTPUT starts with the owners' jumps. On drift it logs
`[egress] ALERT` and re-applies. `ARTEX_EGRESS_FILTER=0` or no privilege drop removes an earlier start's
floor and says so. Port 53 now passes only to resolv.conf nameservers in a refused range, re-read on every
check. A family whose install failed at start-up is retried by each check; jumps are compared exactly with
the post-install `-S` lines, so a negated or extended jump counts as drift. Removal runs only as root.
Root tests in `server/egress_floor_keep_root_linux_test.go` cover a failed start retried, a flush, a rule above the jumps, a
deleted jump, a flushed OUTPUT, an atomic rebuild (curl checked after every iptables call; a flush-then-append
mutation fails it), stale jumps and the filter turned off, and DNS. They pass as root with NET_ADMIN in
`golang:1.26.11-bookworm` on both the nf_tables and legacy backends; the full `./server` suite passes as
root there too.

**2026-11-24: agent egress floor (card `c-b73542`, in review).** On Linux with the privilege drop on,
the server now installs its own iptables chain `ARTEX_AGENT_FLOOR` at start-up, so native root installs
without `egress.sh` are covered too. The chain refuses `intercept.MetadataPrefixes()` (link-local, metadata
addresses, NAT64 forms; matched by `-d` and `conntrack --ctorigdst`) to the exec uid, the MCP uid and the
`-exec-uid-range`; DNS and `ARTEX_EGRESS_ALLOW` pass. The isolation self-test then dials the metadata
endpoints as the executor, and a connection stops a Linux root start unless `ARTEX_ALLOW_METADATA_EGRESS=1`.
**Behaviour change:** a container without NET_ADMIN, or `ARTEX_EGRESS_FILTER=0`, on a cloud host that
answers metadata now refuses to start. Code: `server/egress_floor.go`, `ownerfw/` (a product-neutral
owner-match rule builder), `server/isolation_unix.go` (`NoDial`). `egress.sh` is unchanged and its chain
coexists. Verified as root with NET_ADMIN in `golang:1.26.11-bookworm`
(`TestAgentEgressFloorRefusesMetadataAsRoot`): against a listener on 169.254.169.254, curl as uid 10001
works before the floor and fails after it, the MCP uid fails too and root still works; a DNAT of
169.254.170.2 to loopback is refused. The real binary started natively logs `[egress] the agent egress
floor is installed (ipv4, ipv6) for uids 10001, 10002`. With the filter off and metadata answering it
refuses to start; with the opt-out it starts. Not yet run in the full Docker image together with
`egress.sh`. Follow-ups are on `c-02e554`.
