// Role-gating probe: with seeded rows, do the non-admin roles see any ENABLED control whose
// action the server answers with 403? scripts/e2e/role-gating.sh sets the stack up (throwaway
// Postgres, backend, web UI, Playwright) and calls this file; run it directly only against
// an instance you started yourself (ARTEX_E2E_URL/API/PROXY/DSN/PASSWORD/WORK, see the .sh).
//
// For each role (reviewer, operator; "admin" is a coverage sanity check, off by default) it
// signs in through the login page, then for each page: re-seeds (role-gating-seed.js), loads
// the page, and walks every visible ENABLED control in <main> and in every overlay a click
// opens (dialogs, sheets, menus, selects): inputs are filled, switches and checkboxes
// toggled, buttons clicked, confirmation dialogs confirmed (the database is throwaway),
// tabs walked, the first rows of each table opened. Disabled and read-only controls are
// counted and skipped: those are the gating working. Every HTTP 403 is attributed to the
// control in flight (or to the page load) and listed; any 403 outside a page marked
// `direct` fails the run. Never clicks the header (account menu, sign out, theme).
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { chromium } = require("playwright");
const { ensureSeed, startUpstream, USERS } = require("./role-gating-seed");

const env = (k, d) => process.env[k] || d;
const base = env("ARTEX_E2E_URL", "http://127.0.0.1:26173").replace(/\/$/, "");
const work = env("ARTEX_E2E_WORK", fs.mkdtempSync(path.join(os.tmpdir(), "rolegate-")));
const shots = path.join(work, "shots");
fs.mkdirSync(shots, { recursive: true });
const password = env("ARTEX_E2E_PASSWORD", "");
if (!password) throw new Error("set ARTEX_E2E_PASSWORD");
const seedCfg = { api: env("ARTEX_E2E_API", "http://127.0.0.1:29787"), proxy: env("ARTEX_E2E_PROXY", "127.0.0.1:29788"), dsn: env("ARTEX_E2E_DSN", ""), password };
const ROLES = env("ARTEX_E2E_ROLES", "reviewer operator").split(/\s+/).filter(Boolean);
const ONLY = env("ARTEX_E2E_ONLY", "");
const PAGE_BUDGET_MS = Number(env("ARTEX_E2E_PAGE_BUDGET_MS", "150000"));
const MAX_ACTS = Number(env("ARTEX_E2E_MAX_ACTS", "160"));

/** @typedef {{ name: string, path: (ids: Ids) => string, direct?: boolean }} PageSpec */
/** @typedef {{ taskId: string, findingId: string }} Ids */
/** @type {PageSpec[]} */
const PAGES = [
  { name: "dashboard", path: () => "/dashboard" },
  { name: "system/mcp", path: () => "/system/mcp" },
  { name: "system/notify", path: () => "/system/notify" },
  { name: "system/llm", path: () => "/system/llm" },
  { name: "system/intercept", path: () => "/system/intercept" },
  { name: "system/intercept/approvals", path: () => "/system/intercept/approvals" },
  { name: "system/intercept/assets", path: () => "/system/intercept/assets" },
  { name: "system/skills", path: () => "/system/skills" },
  { name: "system/tools", path: () => "/system/tools" },
  { name: "system/agents", path: () => "/system/agents" },
  { name: "system/agents/detail (custom)", path: () => "/system/agents/detail?key=e2e_agent" },
  { name: "system/agents/detail (worker)", path: () => "/system/agents/detail?key=worker" },
  { name: "system/settings", path: () => "/system/settings" },
  { name: "system/integrations", path: () => "/system/integrations" },
  { name: "system/integrations/imports", path: () => "/system/integrations/imports" },
  { name: "system/logs", path: () => "/system/logs" },
  { name: "system/users", path: () => "/system/users", direct: true },
  { name: "function/traffic", path: () => "/function/traffic" },
  { name: "function/workspace", path: () => "/function/workspace" },
  { name: "function/assets", path: () => "/function/assets" },
  { name: "function/tasks", path: () => "/function/tasks" },
  { name: "function/tasks/detail", path: (i) => `/function/tasks/detail?id=${i.taskId}` },
  { name: "function/findings", path: () => "/function/findings" },
  { name: "function/findings/detail", path: (i) => `/function/findings/detail?id=${i.findingId}` },
  { name: "function/reports", path: () => "/function/reports" },
  { name: "function/llm-records", path: () => "/function/llm-records" },
  { name: "function/commands", path: () => "/function/commands" },
  { name: "function/sync", path: () => "/function/sync" },
  { name: "chat", path: () => "/chat?c=1" },
].filter((p) => !ONLY || p.name.includes(ONLY));

/** Labels never clicked: leaving the session or the page's own chrome. */
const SKIP_LABEL = /^(log ?out|sign ?out|logout)$/i;
/** Overlay buttons that only dismiss. */
const CANCEL_LABEL = /^(cancel|close|back|no|dismiss|not now|×|x)$/i;
/** Run last: they usually consume the row the other controls hang off. */
const DESTRUCTIVE = /delete|remove|clear|purge|reset|revoke|discard|drop|wipe|archive|stop|kill/i;

/** Runs in the page: tags every candidate control under `scope` with data-rg-i and describes it. */
function enumerateInPage({ scope }) {
  document.querySelectorAll("[data-rg-i]").forEach((e) => e.removeAttribute("data-rg-i"));
  const overlaySel = '[role="dialog"],[role="alertdialog"],[role="menu"],[role="listbox"],[data-radix-popper-content-wrapper]';
  const vis = (el) => {
    const r = el.getBoundingClientRect();
    const cs = getComputedStyle(el);
    return r.width > 0 && r.height > 0 && cs.visibility !== "hidden" && cs.display !== "none" && !el.closest('[aria-hidden="true"],[inert]');
  };
  let root;
  if (scope === "main") root = document.querySelector("main");
  else {
    const open = [...document.querySelectorAll(overlaySel)].filter(vis);
    root = open[open.length - 1];
  }
  if (!root) return [];
  const sel = 'button,[role="button"],[role="menuitem"],[role="menuitemcheckbox"],[role="menuitemradio"],[role="switch"],[role="checkbox"],[role="radio"],[role="tab"],[role="combobox"],[role="option"],input,textarea,select';
  const out = [];
  const seen = new Set();
  let n = 0;
  const textOf = (el) => (el.innerText || "").replace(/\s+/g, " ").trim();
  const describe = (el, kind, extra = {}) => {
    const lab = el.id && document.querySelector(`label[for="${CSS.escape(el.id)}"]`);
    const labelledby = el.getAttribute("aria-labelledby");
    const label = (
      el.getAttribute("aria-label") || textOf(el) || (lab && textOf(lab)) || (labelledby && textOf(document.getElementById(labelledby) || el)) ||
      el.closest("label")?.innerText || el.getAttribute("title") || el.getAttribute("placeholder") || el.getAttribute("name") || el.id || el.tagName.toLowerCase()
    ).replace(/\s+/g, " ").trim().slice(0, 60);
    const row = el.closest('tr,li,[role="row"],[data-slot="card"]');
    const ctx = row && row !== el ? textOf(row).slice(0, 40) : "";
    const disabled = !!(el.disabled || el.getAttribute("aria-disabled") === "true" || el.hasAttribute("data-disabled") || el.readOnly || el.closest("fieldset:disabled") || getComputedStyle(el).pointerEvents === "none");
    el.setAttribute("data-rg-i", String(n));
    return { i: n++, kind, label, ctx, disabled, key: `${kind}|${label}|${ctx}`, type: el.type || "", min: el.min || "", filled: !!el.value, ...extra };
  };
  for (const el of root.querySelectorAll(sel)) {
    if (seen.has(el)) continue;
    seen.add(el);
    if (el.closest("header") && el.closest("header").querySelector('[data-sidebar="trigger"]')) continue;
    if (el.tagName === "INPUT" && el.type === "hidden") continue;
    const file = el.tagName === "INPUT" && el.type === "file";
    if (!file && !vis(el)) continue;
    const role = el.getAttribute("role");
    let kind = "button";
    if (file) kind = "file";
    else if (role === "tab") kind = "tab";
    else if (role === "switch" || role === "checkbox" || role === "radio" || (el.tagName === "INPUT" && ["checkbox", "radio"].includes(el.type))) kind = "check";
    else if (el.tagName === "SELECT") kind = "select";
    else if (el.tagName === "INPUT" || el.tagName === "TEXTAREA") kind = "input";
    out.push(describe(el, kind));
  }
  // Clickable table rows: tag the first cell without a control in it (a click on the row's own button is its own control).
  for (const tr of [...root.querySelectorAll("tbody tr")].filter(vis).slice(0, 2)) {
    if (getComputedStyle(tr).cursor !== "pointer") continue;
    const td = [...tr.children].find((c) => !c.querySelector(sel));
    if (td && !td.hasAttribute("data-rg-i")) out.push(describe(td, "row", { label: `row: ${textOf(td).slice(0, 40)}` }));
  }
  return out;
}

const overlayCount = (page) =>
  page.evaluate(() => {
    const sel = '[role="dialog"],[role="alertdialog"],[role="menu"],[role="listbox"],[data-radix-popper-content-wrapper]';
    return [...document.querySelectorAll(sel)].filter((el) => {
      const r = el.getBoundingClientRect();
      return r.width > 0 && r.height > 0 && !el.closest('[aria-hidden="true"]');
    }).length;
  });

const normRoute = (u) => u.replace(/\/\d+(?=\/|$)/g, "/{id}").replace(/[0-9a-f]{8}-[0-9a-f-]{20,}/g, "{uuid}").replace(/\d{6,}-\d+/g, "{id}");
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

/** One role's session: a browser context logged in through the login page. */
async function runRole(browser, role, upstream) {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  const page = await ctx.newPage();
  ctx.on("page", (p) => p !== page && p.close().catch(() => {}));
  page.on("dialog", (d) => d.accept().catch(() => {}));
  const upload = path.join(work, "e2e-upload.txt");
  fs.writeFileSync(upload, "role-gating upload\n");

  /** @type {{control: string, pageName: string}} */
  const cur = { control: "(page load)", pageName: "" };
  const findings = new Map(); // 403s and 401s, keyed
  const calls = new Map(); // mutating calls, keyed
  const pageStats = new Map();
  let shotN = 0;
  const stat = () => {
    if (!pageStats.has(cur.pageName)) pageStats.set(cur.pageName, { acts: 0, disabled: 0, enabled: 0, ms: 0, note: "", controls: [] });
    return pageStats.get(cur.pageName);
  };
  page.on("response", (r) => {
    const u = new URL(r.url());
    if (!u.pathname.startsWith("/api/")) return;
    const m = r.request().method();
    const st = r.status();
    const k = `${cur.pageName}|${cur.control}|${m} ${normRoute(u.pathname)}|${st}`;
    if (st === 403 || st === 401) {
      const e = findings.get(k) || { role, page: cur.pageName, control: cur.control, method: m, route: normRoute(u.pathname), status: st, n: 0 };
      e.n++;
      findings.set(k, e);
      if (e.n === 1 && shotN < 60) page.screenshot({ path: path.join(shots, `${role}-403-${String(++shotN).padStart(2, "0")}.png`) }).catch(() => {});
    } else {
      const reads = m === "GET" || m === "HEAD";
      const e = calls.get(k) || { role, page: cur.pageName, control: cur.control, method: m, route: normRoute(u.pathname), status: st, n: 0 };
      e.n++;
      e.read = reads;
      calls.set(k, e);
    }
  });

  // ---- sign in through the login page ----
  cur.pageName = "login";
  await ensureSeed(seedCfg, { upstream, log: console.log }); // creates the role users
  await page.goto(`${base}/login`, { timeout: 120000 });
  await page.fill("#username", USERS[role] || "ARTEX");
  await page.fill("#password", password);
  await page.click("#agree-terms");
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.waitForURL((u) => !u.pathname.startsWith("/login"), { timeout: 60000 });
  console.log(`[${role}] signed in: ${page.url()}`);

  const settle = async (ms = 450) => {
    await sleep(ms);
  };
  const pathOf = (u) => new URL(u).pathname.replace(/\/$/, "");

  /** Walk the enabled controls of a scope ("main" or the top-most overlay). Returns when none are left. */
  async function walk(scope, spec, url, depth, label, done, budget, reopen) {
    let reopened = 0;
    for (;;) {
      if (Date.now() > budget.deadline || budget.acts >= MAX_ACTS) return;
      if (scope !== "main" && (await overlayCount(page)) === 0) {
        // The overlay closed (a Save, a menu pick): bring it back once per leftover control.
        if (!reopen || reopened++ >= 8) return;
        if (!(await reopen())) return;
      }
      const items = await page.evaluate(enumerateInPage, { scope });
      const st = stat();
      const live = items.filter((i) => !i.disabled && !SKIP_LABEL.test(i.label) && !(scope !== "main" && i.kind === "button" && CANCEL_LABEL.test(i.label)));
      const todo = live.filter((i) => !done.has(i.key));
      if (scope === "main") {
        st.enabled = Math.max(st.enabled, live.length);
        st.disabled = Math.max(st.disabled, items.length - live.length);
      }
      // Inputs first, then plain controls, destructive/submit last; tabs only once nothing else is left.
      const rank = (i) => (i.kind === "tab" ? 9 : i.kind === "input" ? 0 : DESTRUCTIVE.test(i.label) ? 7 : scope !== "main" && i.kind === "button" ? 5 : 3);
      todo.sort((a, b) => rank(a) - rank(b) || a.i - b.i);
      const item = todo[0];
      if (!item) return;
      done.add(item.key);
      budget.acts++;
      st.acts++;
      const name = [label, `${item.kind}:${item.label}${item.ctx ? ` [${item.ctx.slice(0, 20)}]` : ""}`].filter(Boolean).join(" > ");
      cur.control = name;
      st.controls.push(name);
      const loc = page.locator(`[data-rg-i="${item.i}"]`).first();
      const before = await overlayCount(page);
      try {
        if (item.kind === "input") {
          const v = item.type === "email" ? "e2e@example.test" : item.type === "number" ? item.min || "1" : item.type === "password" ? "E2e-pass-123456" : /url|endpoint|webhook|host/i.test(item.label) ? "http://127.0.0.1:1/e2e" : "e2e-probe";
          if (item.type === "range" || item.type === "date" || item.type === "color") continue;
          if (!item.filled) await loc.fill(v, { timeout: 3000 });
          await loc.press("Enter", { timeout: 2000 });
        } else if (item.kind === "file") {
          await loc.setInputFiles(upload, { timeout: 3000 });
        } else if (item.kind === "select") {
          const vals = await loc.locator("option").evaluateAll((os) => os.map((o) => o.value));
          if (vals.length > 1) await loc.selectOption(vals[vals.length - 1], { timeout: 3000 });
        } else {
          await loc.click({ timeout: 3000 });
        }
      } catch {
        cur.control = `${name} (not actionable)`;
        await sleep(100);
        continue;
      }
      await settle();
      if (pathOf(page.url()) !== pathOf(base + url.split("?")[0])) {
        await page.goto(base + url, { waitUntil: "domcontentloaded", timeout: 60000 }).catch(() => {});
        await settle(900);
        if (scope !== "main") return;
        continue;
      }
      if ((await overlayCount(page)) > before && depth < 3) {
        const trigger = { key: item.key };
        await walk("overlay", spec, url, depth + 1, name, new Set(), budget, depth === 0 ? () => reopenTrigger(trigger) : null);
        for (let k = 0; k < 3 && (await overlayCount(page)) > before; k++) {
          await page.keyboard.press("Escape");
          await sleep(250);
        }
        cur.control = name;
      }
    }
  }

  /** Re-click the main-scope control with this key (to reopen a menu or dialog the previous click closed). */
  async function reopenTrigger({ key }) {
    const items = await page.evaluate(enumerateInPage, { scope: "main" });
    const t = items.find((i) => i.key === key && !i.disabled);
    if (!t) return false;
    await page.locator(`[data-rg-i="${t.i}"]`).first().click({ timeout: 3000 }).catch(() => {});
    await sleep(350);
    return (await overlayCount(page)) > 0;
  }

  const ids = { taskId: "1", findingId: "1" };
  for (const spec of PAGES) {
    cur.pageName = spec.name;
    cur.control = "(seed)";
    const seeded = await ensureSeed(seedCfg, { upstream, log: console.log });
    Object.assign(ids, seeded);
    const url = spec.path(ids);
    cur.control = "(page load)";
    const t0 = Date.now();
    await page.goto(base + url, { waitUntil: "domcontentloaded", timeout: 120000 }).catch((e) => console.log(`[${role}] ${spec.name}: goto ${e}`));
    await page.waitForSelector("main", { timeout: 30000 }).catch(() => {});
    await page.waitForLoadState("networkidle", { timeout: 6000 }).catch(() => {});
    await settle(700);
    const inNav = await page.evaluate((p) => [...document.querySelectorAll("a[href]")].some((a) => !a.closest("main") && new URL(a.href).pathname.replace(/\/$/, "") === p), url.split("?")[0]);
    stat().note = inNav ? "in nav" : "not in nav";
    await page.screenshot({ path: path.join(shots, `${role}-${spec.name.replace(/[^a-z0-9]+/gi, "_")}.png`) }).catch(() => {});
    const budget = { deadline: Date.now() + PAGE_BUDGET_MS, acts: 0 };
    await walk("main", spec, url, 0, "", new Set(), budget, null);
    stat().ms = Date.now() - t0;
    const s = stat();
    console.log(`[${role}] ${spec.name.padEnd(34)} ${String(s.acts).padStart(3)} acts, ${String(s.enabled).padStart(3)} enabled / ${String(s.disabled).padStart(3)} disabled, ${Math.round(s.ms / 1000)}s, ${s.note}`);
  }
  await ctx.close();
  return { findings: [...findings.values()], calls: [...calls.values()], pageStats };
}

(async () => {
  const upstream = await startUpstream();
  const browser = await chromium.launch();
  /** @type {Record<string, Awaited<ReturnType<typeof runRole>>>} */
  const results = {};
  try {
    for (const role of ROLES) results[role] = await runRole(browser, role, upstream);
  } finally {
    await browser.close();
    upstream.close();
  }

  const directPages = new Set(PAGES.filter((p) => p.direct).map((p) => p.name));
  const lines = [];
  const out = (s = "") => lines.push(s);
  let failures = 0;
  for (const [role, r] of Object.entries(results)) {
    out(`\n=== ${role}: HTTP 403/401 responses (page | control | request | status | count) ===`);
    if (!r.findings.length) out("(none)");
    for (const f of r.findings) {
      const expected = directPages.has(f.page) && f.control === "(page load)";
      if (!expected) failures++;
      out(`${f.page} | ${f.control} | ${f.method} ${f.route} | ${f.status} | x${f.n}${expected ? " | direct URL to a page this role is not offered (not counted)" : ""}`);
    }
    out(`\n--- ${role}: mutating calls the controls made (page | control | request | status | count) ---`);
    for (const c of r.calls.filter((x) => !x.read)) out(`${c.page} | ${c.control} | ${c.method} ${c.route} | ${c.status} | x${c.n}`);
    out(`\n--- ${role}: controls per page (acts, enabled, disabled) ---`);
    for (const [name, s] of r.pageStats) out(`${name} | ${s.acts} | ${s.enabled} | ${s.disabled} | ${s.note}`);
  }
  out(`\nRESULT: ${failures ? `FAIL, ${failures} 403/401 from enabled controls or page loads` : "PASS, no enabled control or page load produced a 403"}`);
  const text = lines.join("\n");
  console.log(text);
  fs.writeFileSync(path.join(work, "report.txt"), text);
  fs.writeFileSync(path.join(work, "report.json"), JSON.stringify(Object.fromEntries(Object.entries(results).map(([k, v]) => [k, { findings: v.findings, calls: v.calls, pages: Object.fromEntries(v.pageStats) }])), null, 1));
  console.log(`\nreport: ${work}/report.txt  screenshots: ${shots}`);
  process.exit(failures ? 1 : 0);
})().catch((e) => {
  console.error(e);
  process.exit(2);
});
