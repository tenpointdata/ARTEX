# E7 TLS proxy hop — single-host live check (c-6e9c74, 2026-11-24)

Checked branch `ej/20261124-163818-870578` @ `1ee19398` (c-677166, since landed on main). The kind run with an
agent-driven task is `c-67993f` (`2026-11-24-e7-tls-hop-kind.md`).

## Result

**2026-11-24 — E7 TLS proxy hop live-checked on one Docker host (`c-6e9c74`, done; the kind run is
`c-67993f` below).** `helm template` via `docker run alpine/helm` renders with `controlTLS.enabled` true and false,
`helm lint` passes, kubeconform validates every manifest; TLS on: proxy `127.0.0.1:8788`, `proxy-tls` port 8789 on
pod and Service, worker `ARTEX_CONTROL_PROXY=https://<rel>-control-proxy:8789` + `ARTEX_CONTROL_PROXY_TLS_NAME`,
NetworkPolicy 8789; TLS off: `0.0.0.0:8788`, `http://`, policy 8788. No template fix was needed. Compose run with
`tcpdump` in the control netns: worker→`artex:8789` carried TLS only (no request line, header, `Proxy-Authorization`
or token); token-less and unknown-token clients were refused (502) at the relay, the front and plain `:8788`.

Details: isolated compose project (distributed overlay + python `http.server` target + `tcpdump` sidecar in the
control container's netns). The scoped request was recorded under task 1. The worker→`:8789` leg carried 14.7 KB of
TLS records (SNI `artex`). Dialling the front without the CA failed verification. Plaintext appeared only on the
control-internal loopback front→proxy leg. The token row was inserted the way `remoteTaskProxy` does it (no LLM keys).

## Gotchas found

- **No helm binary here:** `docker run --rm -v "$PWD/deploy/helm/artex":/chart:ro alpine/helm:latest template rel /chart [--set …]`
  (`lint` likewise); validate with `docker run -i ghcr.io/yannh/kubeconform -ignore-missing-schemas -`.
- **Compose distributed overlay (c-677166) keeps the plain proxy on `0.0.0.0:8788`** for the host port, so it
  is reachable unencrypted on the Docker network. It refuses token-less clients (checked live), but a worker
  set to `ARTEX_CONTROL_PROXY=http://artex:8788` would send traffic and token in clear (it logs a WARNING).
- **Live-testing beside another stack:** `docker compose -p <name>` with an override that `!reset`s `ports`
  and the `./data`/`./keys` mounts and uses its own image tag (others run `artex:local`). A kind cluster
  `artex-e7` may be running; leave it alone.
