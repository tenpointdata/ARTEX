import { checkSession, isUnreachable } from "./auth.ts";
import assert from "node:assert/strict";
import test from "node:test";

// fakeFetch answers each call with the next step: a [status, body] pair, or an Error to throw.
function fakeFetch(steps) {
  const calls = [];
  const get = async (url, init) => {
    calls.push({ url, init });
    const step = steps[Math.min(calls.length - 1, steps.length - 1)];
    if (step instanceof Error) throw step;
    const [status, body] = step;
    return new Response(typeof body === "string" ? body : JSON.stringify(body), { status });
  };
  return { get, calls };
}

const NO_WAIT = [0, 0];

test("a valid session is reported with its role and permissions", async () => {
  const { get, calls } = fakeFetch([
    [200, { authenticated: true, username: "r", role: "reviewer", permissions: ["read", 7] }],
  ]);
  const s = await checkSession(NO_WAIT, get);
  assert.deepEqual(s, { authenticated: true, username: "r", role: "reviewer", permissions: ["read"] });
  assert.equal(calls.length, 1);
  assert.equal(calls[0].init.cache, "no-store");
});

test("the server's 'not authenticated' is a verdict, asked once", async () => {
  const { get, calls } = fakeFetch([[200, { authenticated: false }]]);
  const s = await checkSession(NO_WAIT, get);
  assert.deepEqual(s, { authenticated: false });
  assert.equal(isUnreachable(s), false);
  assert.equal(calls.length, 1);
});

// c-e8b027: a failed check must not read as signed out, or the layout revokes a valid token.
test("network errors, 5xx and bodies without a verdict are retried, then unreachable", async () => {
  const { get, calls } = fakeFetch([new TypeError("Failed to fetch"), [502, "Bad Gateway"], [200, "not json"]]);
  const s = await checkSession(NO_WAIT, get);
  assert.equal(isUnreachable(s), true);
  assert.equal(s.authenticated, false);
  assert.equal(calls.length, 3);
});

test("a transient failure followed by a verdict returns the verdict", async () => {
  const { get } = fakeFetch([
    [503, { error: "data source unavailable" }],
    [200, { authenticated: true, role: "client_read" }],
  ]);
  const s = await checkSession(NO_WAIT, get);
  assert.equal(s.authenticated, true);
  assert.equal(s.role, "client_read");
});
