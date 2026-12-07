# Custom http tool: gate-off dial checks (card c-f89815)

**Status:** in review (2026-11-24).

**Problem.** With the target gate off (the default), the custom `http` tool's direct (non-proxy) call used
`http.DefaultTransport`. Its only check was `intercept.GateRenderedURL` → `targetCheck.ungated`, which reads
the interceptor's *cached* lookup; the client then resolved the name again with the system resolver. A
short-TTL or rebinding name could pass the check on a benign address and be dialled at 169.254.169.254.

**Fix.** `server/customtool.go` `httpToolTransport`: when the scope carries an Interceptor, a gate-off
direct call also gets the transport with `intercept.PinnedDialer(key, true)`, which routes to
`dialUngated`: a fresh lookup, the asset block rules and the metadata deny, then a dial of only the checked
addresses (as WebFetch and SOCKS5 already did). No scope (the operator's test endpoint) or no Interceptor
keeps `http.DefaultTransport`. The proxy path is unchanged.

**Tests.**
- `TestCustomHTTPGateOffDialChecksFreshLookup`: the normal gate-off call reaches its target; a name
  re-answered to 169.254.169.254 between check and dial gets `TARGET_RULE_BLOCKED`, is never dialled, and
  one denied audit row is written. Fails without the fix.
- `TestGateOffTaskIsUnchanged`: lookups are counted per tool. The http tool adds exactly one (its dial),
  the command tool none. Main's earlier "one lookup per connection" (3 lookups for 3 hits) held only because
  the http tool's dial bypassed the interceptor.
