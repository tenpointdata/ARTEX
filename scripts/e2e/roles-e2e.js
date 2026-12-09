// Role probes for the E2 integrations UI (c-119206) and the finding detail (c-81193b): signed in as a reviewer and as
// a client_read user, every page must hide the controls the server refuses that role
// (server/rbac_policy.go) and must not send a request the server answers with 403.
//
// Called by integrations-e2e.js while its tracker and pushed finding still exist.
// Needs ARTEX_E2E_DSN (psql on PATH) to put the finding's assets in the client's
// company, since an imported finding has no company of its own.
const { execFileSync } = require("node:child_process");

const PASSWORD = "e2e-role-password-42";

// probeRoles(browser, { base, api, check, shot, findingId, findingTitle, tracker, dsn })
//   api: the admin page's JSON fetcher; check: the scenario's reporter.
async function probeRoles(browser, o) {
  const { base, api, check, findingId, tracker, dsn } = o;
  const company = await api("/companies", post({ name: `E2E client ${Date.now()}` }));
  check("roles: company created", company.status < 300, company.status);
  psql(dsn, `UPDATE assets SET company_id = ${Number(company.body.id)}
    WHERE id IN (SELECT e.v::bigint FROM findings f, jsonb_array_elements_text(f.asset_ids) e(v)
                 WHERE f.id = ${Number(findingId)})`);
  const user = async (username, role) => {
    const r = await api("/users", post({ username, password: PASSWORD, role }));
    check(`roles: ${role} user created`, r.status === 201, r.status);
    return r.body;
  };
  await user("e2e-reviewer", "reviewer");
  const client = await user("e2e-client", "client_read");
  const bind = await api(`/users/${client.id}/companies`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ company_ids: [Number(company.body.id)] }),
  });
  check("roles: client bound to the company", bind.status < 300, bind.status);

  await asRole(browser, o, "e2e-reviewer", async (page, open) => {
    await probeSessionCheckFailure(page, o, open);
    await open("/system/integrations");
    await page.getByRole("row", { name: new RegExp(tracker) }).waitFor({ timeout: 30000 });
    await o.shot("10-reviewer-integrations");
    const row = page.getByRole("row", { name: new RegExp(tracker) });
    check("reviewer: no Add tracker", (await page.getByRole("button", { name: "Add tracker" }).count()) === 0);
    // Main shows the enable switch to every role, disabled without admin.
    const sw = row.getByRole("switch");
    check("reviewer: enable switch disabled", (await sw.count()) === 0 || (await sw.isDisabled()));
    check("reviewer: no Edit/Delete/Sync", (await row.getByRole("button").count()) === 0);
    check("reviewer: tracker name is not a button", (await row.getByRole("button", { name: tracker }).count()) === 0);

    await open("/system/integrations/imports");
    await page.getByText("Past imports").waitFor({ timeout: 30000 });
    check("reviewer: no import form", (await page.locator("#import-file").count()) === 0);
    check("reviewer: past imports listed", (await page.getByRole("row").count()) > 1);

    await open("/function/findings");
    check("reviewer: bulk bar shown for a selected row", await selectFirstRow(page));
    check("reviewer: no bulk Push to tracker", (await pushControls(page)) === 0);

    await open(`/function/findings/detail?id=${findingId}`);
    const card = page.locator("div[data-slot=card]").filter({ hasText: "Tickets" });
    await card.first().waitFor({ timeout: 30000 });
    await o.shot("11-reviewer-detail");
    check("reviewer: Tickets card shown", (await card.count()) >= 1);
    check("reviewer: no Push to tracker on detail", (await pushControls(page)) === 0);
    // c-81193b: review keeps the triage pickers; retest and linking traffic need operate.
    const controls = await detailControls(page);
    check("reviewer: severity/status/report-stage pickers shown", controls.pickers === 3, controls.pickers);
    check("reviewer: no Start retest", controls.retest === 0);
    check("reviewer: no Link traffic", controls.link === 0);
  });

  await asRole(browser, o, "e2e-client", async (page, open) => {
    await open(`/function/findings/detail?id=${findingId}`);
    await page.waitForTimeout(1500);
    await o.shot("12-client-detail");
    const title = (await page.getByText(o.findingTitle).count()) > 0;
    check("client: finding detail loads", title, o.findingTitle);
    check(
      "client: no Tickets card",
      (await page.locator("div[data-slot=card]").filter({ hasText: "Not pushed to a tracker yet." }).count()) +
        (await page.getByRole("columnheader", { name: "Remote state" }).count()) ===
        0,
    );
    check("client: no Push to tracker on detail", (await pushControls(page)) === 0);
    // c-81193b: client_read has neither review (pickers) nor operate (retest, link traffic).
    const controls = await detailControls(page);
    check("client: no severity/status/report-stage pickers", controls.pickers === 0, controls.pickers);
    check("client: no Start retest", controls.retest === 0);
    check("client: no Link traffic", controls.link === 0);
    await open("/function/findings");
    await selectFirstRow(page);
    check("client: no bulk Push to tracker", (await pushControls(page)) === 0);
  });
}

// asRole signs username in on a fresh context, runs fn and reports every /api 403.
async function asRole(browser, o, username, fn) {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  const page = await ctx.newPage();
  const refused = [];
  page.on("response", (r) => {
    if (r.status() === 403 && new URL(r.url()).pathname.startsWith("/api/")) refused.push(r.url());
  });
  const shot = o.shot;
  o.shot = (name) => (shot ? shot(name, page) : null);
  const open = (p) => page.goto(o.base + p, { waitUntil: "networkidle", timeout: 120000 });
  try {
    await signIn(page, o.base, username);
    if (!(await sessionHolds(page))) throw new Error("session rejected right after sign-in");
    await fn(page, open);
  } catch (e) {
    o.check(`${username}: probe completed`, false, String(e).split("\n")[0]);
    await o.shot(`zz-${username}-failure`);
  } finally {
    o.check(`${username}: no 403 from /api`, refused.length === 0, refused.join(", "));
    o.shot = shot;
    await ctx.close();
  }
}

async function signIn(page, base, username) {
  await page.goto(`${base}/login`, { timeout: 120000 });
  await page.fill("#username", username);
  await page.fill("#password", PASSWORD);
  await page.click("#agree-terms");
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.waitForURL((u) => !u.pathname.startsWith("/login"), { timeout: 30000 });
}

// sessionHolds asks the server whether the page's cookie is a live session.
async function sessionHolds(page) {
  await page.waitForLoadState("networkidle");
  return page.evaluate(async () => {
    const r = await fetch("/api/auth/session");
    return Boolean((await r.json().catch(() => null))?.authenticated);
  });
}

// probeSessionCheckFailure (c-e8b027): a session check that gets no answer must not
// sign the user out. The layout used to read any failed GET /api/auth/session as
// "signed out" and call logout, which revoked the valid token. A one-off failure is
// retried; while the server stays unreachable the layout offers Retry instead.
async function probeSessionCheckFailure(page, o, open) {
  const logouts = [];
  const onRequest = (r) => new URL(r.url()).pathname === "/api/auth/logout" && logouts.push(r.url());
  page.on("request", onRequest);
  let failures = 1;
  const fail = (route) => (failures-- > 0 ? route.fulfill({ status: 502, body: "Bad Gateway" }) : route.continue());
  const alert = page.getByRole("alert").filter({ hasText: "Could not check your session" });
  await page.route("**/api/auth/session", fail);
  await open("/function/findings");
  await page.locator("[data-slot=sidebar-inset]").waitFor({ timeout: 30000 });
  o.check("session: one failed check is retried", (await alert.count()) === 0 && failures < 0);
  failures = Number.POSITIVE_INFINITY;
  await open("/function/findings");
  const shown = await alert.waitFor({ timeout: 15000 }).then(
    () => true,
    () => false,
  );
  o.check("session: unreachable server offers Retry", shown);
  await page.unroute("**/api/auth/session", fail);
  await alert.getByRole("button", { name: "Retry" }).click();
  await page.locator("[data-slot=sidebar-inset]").waitFor({ timeout: 30000 });
  page.off("request", onRequest);
  o.check("session: no logout on a failed check", logouts.length === 0, logouts.join(", "));
  o.check("session: still signed in after Retry", await sessionHolds(page));
}

// selectFirstRow ticks the first findings row, so the bulk bar renders; false when
// the table offers no selection.
async function selectFirstRow(page) {
  const box = page.locator("tbody tr").first().getByRole("checkbox");
  await page.locator("tbody tr").first().waitFor({ timeout: 30000 });
  if ((await box.count()) === 0) return false;
  await box.first().click();
  return page
    .getByText(/\d+ selected/)
    .first()
    .waitFor({ timeout: 10000 })
    .then(() => true)
    .catch(() => false);
}

// detailControls counts the finding detail's role-gated controls: the Status card's
// pickers (Severity, Triage status, Report stage), Start retest and Link traffic. It
// waits for the retest and traffic cards to finish loading first.
async function detailControls(page) {
  await page.getByText("Vulnerability retest").first().waitFor({ timeout: 30000 });
  await page.getByText(/^Linked traffic/).first().waitFor({ timeout: 30000 });
  await page.waitForLoadState("networkidle");
  const status = page.locator("div[data-slot=card]").filter({ hasText: "Triage status" });
  return {
    pickers: await status.getByRole("combobox").count(),
    retest: await page.getByRole("button", { name: "Start retest" }).count(),
    link: await page.getByRole("button", { name: "Link traffic" }).count(),
  };
}

const pushControls = (page) => page.getByRole("combobox", { name: "Push to tracker" }).count();

const post = (body) => ({
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

function psql(dsn, sql) {
  if (!dsn) throw new Error("set ARTEX_E2E_DSN for the role probes");
  execFileSync("psql", [dsn, "-v", "ON_ERROR_STOP=1", "-qc", sql], { stdio: "pipe" });
}

module.exports = { probeRoles };
