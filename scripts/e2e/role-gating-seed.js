// Seed for the role-gating probe (scripts/e2e/role-gating-e2e.js): one of everything a
// non-admin can see rows of, so their per-row controls get exercised. Idempotent and
// cheap: the probe calls ensureSeed() before every page because a control it clicks (a
// confirmed Delete, an Allow) may consume a row.
//
// Everything points at loopback; nothing here can reach another host. APIs where one
// exists, direct SQL where none does (findings, pending intercept approvals), and the
// recording proxy for traffic (the store is SQLite behind the proxy, not Postgres).
const http = require("node:http");
const { execFileSync } = require("node:child_process");

/** @typedef {{ api: string, proxy: string, dsn: string, password: string }} SeedConfig */

const NAMES = {
  mcp: "e2e-mcp",
  channel: "e2e-hook",
  llm: "e2e-llm",
  skill: "e2e-skill",
  company: "E2E Co",
  task: "e2e task",
  hook: "e2e-hook-tamper",
  rule: "e2e-rewrite-rule",
  agent: "e2e_agent",
};
const USERS = { reviewer: "rg-reviewer", operator: "rg-operator" };

/** A loopback upstream the recording proxy forwards to: plain GET, a POST, and an SSE stream. */
function startUpstream() {
  const server = http.createServer((req, res) => {
    if (req.url.startsWith("/events")) {
      res.writeHead(200, { "content-type": "text/event-stream", "cache-control": "no-cache" });
      let n = 0;
      const t = setInterval(() => {
        res.write(`id: ${n}\nevent: tick\ndata: {"n":${n}}\n\n`);
        if (++n >= 4) {
          clearInterval(t);
          res.end();
        }
      }, 40);
      return;
    }
    const chunks = [];
    req.on("data", (c) => chunks.push(c));
    req.on("end", () => {
      res.writeHead(200, { "content-type": "application/json", "set-cookie": "sid=e2e; Path=/" });
      res.end(JSON.stringify({ ok: true, path: req.url, echo: Buffer.concat(chunks).toString() }));
    });
  });
  return new Promise((resolve) => server.listen(0, "127.0.0.1", () => resolve(server)));
}

/** One request through the recording proxy (absolute-URI form), body fully drained. */
function viaProxy(proxy, url, method, body) {
  const [host, port] = proxy.split(":");
  return new Promise((resolve, reject) => {
    const req = http.request({ host, port: Number(port), method, path: url, headers: { host: new URL(url).host, "content-type": "application/json" } }, (res) => {
      res.resume();
      res.on("end", resolve);
    });
    req.on("error", reject);
    req.end(body);
  });
}

/** @param {SeedConfig} cfg */
function makeClient(cfg) {
  let token = "";
  /** @type {(method: string, path: string, body?: unknown) => Promise<{status: number, text: string, json: any}>} */
  const call = async (method, path, body) => {
    const r = await fetch(cfg.api + path, {
      method,
      headers: { "content-type": "application/json", ...(token ? { authorization: `Bearer ${token}` } : {}) },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const text = await r.text();
    let json = null;
    try {
      json = JSON.parse(text);
    } catch {}
    return { status: r.status, text, json };
  };
  return {
    call,
    async login() {
      const r = await call("POST", "/api/auth/login", { username: "ARTEX", password: cfg.password });
      token = r.json && r.json.token;
      if (!token) throw new Error(`admin login failed: ${r.status} ${r.text}`);
    },
  };
}

const sql = (dsn, q) => execFileSync("psql", [dsn, "-v", "ON_ERROR_STOP=1", "-q", "-t", "-A", "-c", q], { encoding: "utf8" }).trim();

/**
 * Create what is missing. Returns ids the probe needs.
 * @param {SeedConfig} cfg
 * @param {{ upstream: import("node:http").Server, log: (m: string) => void }} ctx
 */
async function ensureSeed(cfg, ctx) {
  const c = makeClient(cfg);
  await c.login();
  const have = async (path, name) => (await c.call("GET", path)).text.includes(`"${name}"`);
  const must = (what, r, ok = [200, 201]) => {
    if (!ok.includes(r.status)) throw new Error(`seed ${what}: ${r.status} ${r.text.slice(0, 200)}`);
    return r;
  };

  const users = (await c.call("GET", "/api/users")).text;
  for (const [role, name] of Object.entries(USERS)) {
    if (!users.includes(`"${name}"`)) must(`user ${name}`, await c.call("POST", "/api/users", { username: name, password: cfg.password, role }));
  }

  const up = `127.0.0.1:${ctx.upstream.address().port}`;
  if (!(await have("/api/mcp", NAMES.mcp))) {
    must("mcp", await c.call("POST", "/api/mcp", { name: NAMES.mcp, transport: "http", url: "http://127.0.0.1:1/mcp", enabled: false, args: [], env: {} }));
  }
  // The built-in MCP rows (a stdio "playwright-mcp", an http ScopeSentry) must not be able to
  // spawn or reach anything if a probe ever clicked Refresh on them: point them at nothing.
  for (const m of (await c.call("GET", "/api/mcp")).json?.servers || []) {
    if (m.transport === "stdio" && m.command !== "false") must(`mcp ${m.name}`, await c.call("POST", "/api/mcp", { ...m, command: "false", args: [], enabled: false }));
    if (m.transport === "http" && !String(m.url || "").startsWith("http://127.0.0.1:")) must(`mcp ${m.name}`, await c.call("POST", "/api/mcp", { ...m, url: "http://127.0.0.1:1/mcp", enabled: false }));
  }
  if (!(await have("/api/notify/channels", NAMES.channel))) {
    must("channel", await c.call("POST", "/api/notify/channels", { name: NAMES.channel, kind: "webhook", enabled: false, config: { url: "http://127.0.0.1:1/hook" } }));
  }
  if (!(await have("/api/llm/profiles", NAMES.llm))) {
    must("llm profile", await c.call("POST", "/api/llm/profiles", { name: NAMES.llm, format: "openai", base_url: "http://127.0.0.1:1/v1", model: "e2e-model", api_key: "sk-e2e-not-real" }));
  }
  if (!(await have("/api/skills", NAMES.skill))) {
    must("skill", await c.call("POST", "/api/skills", { name: NAMES.skill, description: "Seeded by the role-gating probe", instructions: "# e2e\nNothing to do." }));
  }

  let company = (await c.call("GET", "/api/companies")).json?.find?.((x) => x.name === NAMES.company);
  if (!company) {
    must("company", await c.call("POST", "/api/companies", { name: NAMES.company, scope: [] }));
    company = (await c.call("GET", "/api/companies")).json.find((x) => x.name === NAMES.company);
  }
  must(
    "assets",
    await c.call("POST", "/api/assets", {
      assets: [
        { type: "root_domain", domain: "e2e.test" },
        { type: "subdomain", domain: "www.e2e.test", record_type: "A", record_value: ["127.0.0.1"] },
        { type: "ip", ip: "127.0.0.1", bound_domains: ["www.e2e.test"], open_ports: [{ port: 8080, service: "http" }] },
        { type: "app", app_name: "E2EApp", bundle_id: "com.e2e.app", category: "tools" },
        { type: "service", url: "http://127.0.0.1:8080/", service_ip: "127.0.0.1", page_title: "E2E", status_code: 200 },
        { type: "service", ip: "127.0.0.1", port: 2222, service_name: "ssh" },
        { type: "endpoint", url: "http://127.0.0.1:8080/api/x", method: "GET", service_ip: "127.0.0.1", params: [{ name: "q", in: "query" }] },
      ],
    }),
  );

  // A task (created, never started: no LLM is active) with a credential.
  let task = (await c.call("GET", "/api/tasks")).json?.tasks?.find((t) => t.name === NAMES.task);
  const cred = { domain: "127.0.0.1", username: "alice", password: "hunter2-e2e", note: "seeded" };
  if (!task) {
    task = must(
      "task",
      await c.call("POST", "/api/tasks", {
        name: NAMES.task,
        description: NAMES.task,
        goal: "Check the loopback web service at http://127.0.0.1:8080 and report whether its login page leaks stack traces; success is a captured response.",
        company_ids: [company.id],
        credentials: [cred],
      }),
    ).json;
  } else if (!(await c.call("GET", `/api/tasks/${task.id}/credentials`)).text.includes('"alice"')) {
    must("credential", await c.call("POST", `/api/tasks/${task.id}/credentials`, cred));
  }

  // Findings and pending approvals have no create API: SQL.
  sql(
    cfg.dsn,
    `INSERT INTO findings(task_id,vulnclass,name,severity,summary,evidence,status)
     SELECT ${Number(task.id)},'xss','E2E reflected XSS','high','Seeded finding','GET /?q=x','pending'
      WHERE NOT EXISTS (SELECT 1 FROM findings WHERE name='E2E reflected XSS');
     INSERT INTO findings(task_id,vulnclass,name,severity,summary,evidence,status)
     SELECT ${Number(task.id)},'info','E2E banner','low','Seeded finding','Server: x','confirmed'
      WHERE NOT EXISTS (SELECT 1 FROM findings WHERE name='E2E banner')`,
  );
  const pending = Number(sql(cfg.dsn, "SELECT count(*) FROM intercept_pending WHERE status='pending'"));
  for (let i = pending; i < 3; i++) {
    sql(
      cfg.dsn,
      `INSERT INTO intercept_pending(task_id,agent_name,tool_name,tool_input,status,reason,target_key)
       VALUES ('${Number(task.id)}','worker','bash','{"command":"curl http://127.0.0.1:8080/"}','pending','seeded','e2e-${Date.now()}-${i}')`,
    );
  }

  // Tamper hook and rewrite rule (both created disabled / left disabled).
  if (!(await have("/api/traffic/hooks", NAMES.hook))) {
    must("tamper hook", await c.call("POST", "/api/traffic/hooks", { name: NAMES.hook, phase: "request", priority: 0, matchers: {}, source: "package hook\n\nfunc OnRequest(req *Request) error {\n\treturn nil\n}\n", note: "seeded" }));
  }
  if (!(await have("/api/traffic/rewrite-rules", NAMES.rule))) {
    must("rewrite rule", await c.call("POST", "/api/traffic/rewrite-rules", { name: NAMES.rule, enabled: false, phase: "request", priority: 0, matchers: { host: "127.0.0.1" }, actions: [{ type: "set_header", name: "X-E2E", value: "1" }], note: "seeded" }));
  }

  // Workspace files, a chat, a custom agent with a trigger.
  must("workspace file", await c.call("POST", "/api/workspace/write", { path: "e2e/hello.txt", content: "hello from the role-gating seed\n" }));
  must("workspace dir", await c.call("POST", "/api/workspace/mkdir", { path: "e2e/sub" }), [200, 201, 409]);
  if (!(await c.call("GET", "/api/conversations")).text.includes('"e2e chat"')) {
    must("conversation", await c.call("POST", "/api/conversations", { agent_key: "mainagent", title: "e2e chat" }));
  }
  if (!(await have("/api/agents", NAMES.agent))) {
    must("agent", await c.call("POST", "/api/agents", { key: NAMES.agent, name: NAMES.agent, description: "seeded" }));
  }
  if (!/"id":/.test((await c.call("GET", `/api/agents/${NAMES.agent}/triggers`)).text)) {
    must("trigger", await c.call("POST", `/api/agents/${NAMES.agent}/triggers`, { enabled: false, on_finding: true, finding_message: "seeded" }));
  }

  // Recorded traffic: a plain exchange, a POST, and an SSE stream (stream messages).
  const traffic = (await c.call("GET", "/api/traffic")).json;
  if (!traffic || !(traffic.exchanges || []).length) {
    await viaProxy(cfg.proxy, `http://${up}/page?x=1`, "GET");
    await viaProxy(cfg.proxy, `http://${up}/login`, "POST", JSON.stringify({ user: "alice" }));
    await viaProxy(cfg.proxy, `http://${up}/events`, "GET");
  }
  return { taskId: String(task.id), findingId: sql(cfg.dsn, "SELECT id FROM findings ORDER BY id LIMIT 1"), conversationId: "" };
}

module.exports = { ensureSeed, startUpstream, makeClient, USERS, NAMES };
