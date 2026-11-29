# Gate-off test lookups and local Postgres tests (c-3157b4, 2026-11-24)

## TestGateOffTaskIsUnchanged

The test used to want zero resolver lookups with the gate off, which predates the always-on egress
checks (d9964fc: the asset block rules and the metadata deny resolve the names of the connections the
platform opens). **Decision:** change the test, not the code. Stopping resolution would weaken a
guardrail.

Main's 8ceb1ddf1 fixed the same test independently by asserting lookups == hits ("one per platform
connection"). That held only by coincidence: all 3 lookups came from WebFetch, and the http tool added
none because with the gate off its dial went through `http.DefaultTransport`, not `dialUngated` (a TOCTOU
on the metadata deny, card `c-f89815`, since fixed: `docs/handoff/2026-11-24-http-tool-gate-off-dial.md`).
The merged test asserts per phase:
- WebFetch resolves at least once (a hook check, then a fresh lookup at each dial).
- The custom http tool adds exactly one lookup, the fresh lookup of its dial.
- The command tool adds no lookup.
- Only the target's own name is looked up, and no target rows are written.

## Running the Postgres-backed tests locally (macOS)

- Use a throwaway cluster, never the compose database:
  `initdb -D $D/data -U postgres -A trust`, then
  `LC_ALL=C pg_ctl -D $D/data -o "-p 55433 -k $D -c listen_addresses=127.0.0.1" start`.
  Without `LC_ALL=C`, the postmaster exits with "became multithreaded during startup".
- Then set `ARTEX_PG_DSN=postgres://postgres@127.0.0.1:55433/postgres?sslmode=disable`.
- On such a cluster two tests fail because of the environment, not the code:
  - `TestConnectWithoutPasswordRealPG` needs password auth: use `initdb -A scram-sha-256` with a password.
  - `TestManagerSOCKS5UDPOptInAndAssetBlockRuleDropsDatagram` needs a 127.0.0.2 alias
    (`sudo ifconfig lo0 alias 127.0.0.2`).
- `scripts/verify.sh` uses `mapfile`, which macOS's bash 3.2 lacks: run it with Homebrew bash.
- At main 771653d37 (2026-11-29), four record_fact refresh tests fail on a fresh database: card `c-d96d2b`.
