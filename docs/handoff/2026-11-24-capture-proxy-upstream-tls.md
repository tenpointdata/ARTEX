# Capture proxy: per-host upstream TLS trust (card c-8d54d5)

**Status:** in review (2026-11-24, verified 2026-11-24 against Postgres 17 and live pip/git; Docker image build unchecked).

**What.** The capture proxy verifies upstream TLS except for hosts named by an enabled allow rule of an
active task that no global or task block rule hits (`server/upstream_tls.go`, `db.HostInTaskAllowScope`),
so self-signed in-scope targets work with no env var. Registries, code hosts and OS mirrors
(`traffic/upstream_trust.go`) are always verified, even with `ARTEX_CAPTURE_INSECURE_UPSTREAM=1`.
Tests: `traffic/upstream_trust_test.go`, `server/upstream_tls_pg_test.go` (full path against PG),
`traffic/upstream_trust_live_test.go` (`ARTEX_LIVE_NET=1`, real pip and git).

## Gotchas

- go-mitmproxy is a vendored, patched copy (`third_party/go-mitmproxy`, `replace` in `go.mod`) that
  adds a per-host upstream TLS hook (`Options.UpstreamInsecure`). To upgrade it, re-copy the packages
  and re-apply the patch in `third_party/go-mitmproxy/ARTEX_PATCH.md`; the Dockerfile copies
  `third_party/` before `go mod download`. Its shared client (used when a rewrite rule changes host or
  scheme) refuses IP-addressed https targets (fails closed). go-mitmproxy mints IP-target certificates
  without an IP SAN, so a client verifying the proxy fails on `https://<ip>/` (pre-existing).

## Decisions

- **2026-11-24** — `c-8d54d5`: vendored and patched go-mitmproxy rather than a double-MITM transport
  (keeps ALPN/h2 and TLS state). Any active task's allow rules count, because at the time the proxy
  could not attribute a request to a task (main's run scopes, `traffic/scope.go`, could now narrow this:
  follow-up under `c-5a6f96`). No DNS lookup, so CIDR rules cover IP-addressed targets only. Both SNI and
  dialled host must be in scope. Registries are always verified. Policy cached 5 s, fails closed.
