// Tests for the Needs you bell's rows, actions and toast. Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { needRows, needKeys, toastFor } from "../../internal/web/static/js/needs-bell-logic.js";

const empty = { questions: [], stuck: [], access: [], agentRequests: [], mcpRequests: [], modRequests: [], workRequests: [], fillIns: [], libraryProposals: [], accountError: "" };
const proj = (id, name, extra) => ({ id, name, agents: [{ id: 1, name: "Atlas" }], ...empty, ...extra });
const paths = (row) => row.actions.map((a) => a.path);

test("work request row has Approve/Decline", () => {
  const [r] = needRows(proj(2, "Shop", { workRequests: [{ id: 7, fromProject: "Billing", title: "Add /export" }] }));
  assert.equal(r.key, "w:7");
  assert.equal(r.text, "Billing asks for work: Add /export");
  assert.deepEqual(r.actions.map((a) => a.label), ["Approve", "Decline"]);
  assert.deepEqual(paths(r), ["/api/project-requests/7/approve", "/api/project-requests/7/dismiss"]);
  assert.equal(r.actions[0].primary, true);
});

test("ask command row has four actions", () => {
  const [r] = needRows(proj(2, "Shop", { access: [{ id: 4, agentName: "Atlas", prefix: "git push", kind: "ask", hasShell: true, taskId: 9, ref: "T-9" }] }));
  assert.equal(r.text, "Atlas wants to run git push");
  assert.deepEqual(r.actions.map((a) => a.label), ['Allow "git push" on T-9', "Allow in project", "Block", "Dismiss"]);
  assert.deepEqual(paths(r), ["/api/access/4/allow-task", "/api/access/4/allow-project", "/api/access/4/block-project", "/api/access/4/dismiss"]);
});

test("ask without shell has no Allow in project", () => {
  const [r] = needRows(proj(2, "Shop", { access: [{ id: 4, agentName: "Atlas", prefix: "make", kind: "ask", hasShell: false }] }));
  assert.deepEqual(r.actions.map((a) => a.label), ['Allow "make" in chat', "Block", "Dismiss"]);
});

test("package denial offers Allow package installs", () => {
  const [r] = needRows(proj(2, "Shop", { access: [{ id: 5, agentName: "Atlas", tool: "Bash", canEnablePackages: true }] }));
  assert.deepEqual(paths(r), ["/api/access/5/enable-packages", "/api/access/5/dismiss"]);
});

test("web denial offers Allow web on the task and for the agent", () => {
  const [r] = needRows(proj(2, "Shop", { access: [{ id: 6, agentName: "Atlas", tool: "WebFetch", taskId: 9, ref: "T-9", canAllowWeb: true }] }));
  assert.deepEqual(paths(r), ["/api/access/6/allow-web-task", "/api/access/6/enable-web", "/api/access/6/dismiss"]);
  assert.equal(r.actions[0].label, "Allow web on T-9");
  const [c] = needRows(proj(2, "Shop", { access: [{ id: 7, agentName: "Atlas", tool: "WebFetch", canAllowWeb: true }] }));
  assert.equal(c.actions[0].label, "Allow web in chat");
});

test("MCP with secrets has no Install", () => {
  const [a] = needRows(proj(2, "Shop", { mcpRequests: [{ id: 3, agentName: "Atlas", name: "linear", secrets: [], command: "npx" }] }));
  assert.deepEqual(paths(a), ["/api/mcp-requests/3/install", "/api/mcp-requests/3/decline"]);
  assert.deepEqual(a.actions[0].body, {});
  const [b] = needRows(proj(2, "Shop", { mcpRequests: [{ id: 3, agentName: "Atlas", name: "linear", secrets: ["API_KEY"] }] }));
  assert.deepEqual(b.actions, []);
});

test("question row carries options", () => {
  const [r] = needRows(proj(2, "Shop", { questions: [{ id: 11, agentId: 1, text: "Which DB?", options: ["Postgres", "SQLite"] }] }));
  assert.equal(r.key, "q:11");
  assert.equal(r.text, "Atlas asks: Which DB?");
  assert.deepEqual(r.answer, { id: 11, options: ["Postgres", "SQLite"] });
  assert.deepEqual(r.actions, []);
});

test("only small chat questions are answered in the bell; a task's question opens the task", () => {
  const long = "x".repeat(201);
  const rows = needRows(proj(2, "Shop", { questions: [
    { id: 1, agentId: 1, text: "Which DB?", options: ["A"], taskId: 9 },
    { id: 2, agentId: 1, text: long, options: ["A"] },
    { id: 3, agentId: 1, text: "Schema:\n```sql\nCREATE TABLE t (id int);\n```", options: [] },
  ], fillIns: [{ taskId: 4, number: 4, open: 1 }] }));
  assert.equal(rows[0].answer, undefined);
  assert.equal(rows[0].href, "#/p/2/tasks/9");
  assert.equal(rows[1].answer, undefined);
  assert.equal(rows[1].href, undefined);
  assert.equal(rows[2].answer, undefined);
  assert.equal(rows[3].href, "#/p/2/tasks/4");
});

test("stuck row nudges, account row comes first", () => {
  const rows = needRows(proj(2, "Shop", { stuck: [{ taskId: 8, ref: "T-8" }], accountError: "401", accountName: "Work" }));
  assert.deepEqual(rows.map((r) => r.key), ["c:2", "s:8"]);
  assert.equal(rows[0].text, "Claude account Work failed");
  assert.deepEqual(paths(rows[1]), ["/api/tasks/8/nudge"]);
});

test("usage limit row switches to the accounts that work", () => {
  const usage = { waiting: true, accountName: "Default", switchTo: [{ id: 3, name: "Spare", until: "2999-01-01T00:00:00Z" }, { id: 5, name: "Work" }] };
  const [r] = needRows(proj(2, "Shop", { usage }));
  assert.equal(r.key, "u:2");
  assert.match(r.text, /^Claude usage limit on Default/);
  assert.deepEqual(r.actions.map((a) => [a.label, a.path, a.body.accountId, !!a.primary]),
    [["Switch to Work", "/api/projects/2/switch-account", 5, true]]); // Spare is used up too
  assert.equal(needRows(proj(2, "Shop", { usage: { ...usage, waiting: false } })).length, 0);
});

const resp = (...projects) => ({ total: 0, projects });

test("first read toasts nothing", () => {
  const r = resp(proj(2, "Shop", { stuck: [{ taskId: 8, ref: "T-8" }] }));
  assert.equal(toastFor(null, r, 0), null);
});

test("current project does not toast", () => {
  const prev = needKeys(resp());
  const r = resp(proj(2, "Shop", { stuck: [{ taskId: 8, ref: "T-8" }] }));
  assert.equal(toastFor(prev, r, 2), null);
});

test("one new item names it", () => {
  const prev = needKeys(resp(proj(2, "Shop", { stuck: [{ taskId: 8, ref: "T-8" }] })));
  const r = resp(proj(2, "Shop", { stuck: [{ taskId: 8, ref: "T-8" }], workRequests: [{ id: 7, fromProject: "Billing", title: "Add /export" }] }));
  assert.equal(toastFor(prev, r, 5), "Shop: Billing asks for work: Add /export");
});

test("several in one project count", () => {
  const r = resp(proj(2, "Shop", { stuck: [{ taskId: 8, ref: "T-8" }, { taskId: 9, ref: "T-9" }] }));
  assert.equal(toastFor(needKeys(resp()), r, 0), "Shop: 2 new items");
});

test("two projects summarize", () => {
  const r = resp(proj(2, "Shop", { stuck: [{ taskId: 8, ref: "T-8" }] }), proj(3, "Blog", { stuck: [{ taskId: 1, ref: "T-1" }] }));
  assert.equal(toastFor(needKeys(resp()), r, 0), "2 projects need you");
});

test("MCP row shows the exact command", () => {
  const [a] = needRows(proj(2, "Shop", { mcpRequests: [{ id: 3, agentName: "Atlas", name: "linear", secrets: [], command: "npx", args: ["-y", "linear-mcp"] }] }));
  assert.equal(a.code, "npx -y linear-mcp");
  const [b] = needRows(proj(2, "Shop", { mcpRequests: [{ id: 3, agentName: "Atlas", name: "linear", secrets: [], url: "https://mcp.linear.app/mcp" }] }));
  assert.equal(b.code, "https://mcp.linear.app/mcp");
});

test("MCP row with nothing to show has no Install", () => {
  const [a] = needRows(proj(2, "Shop", { mcpRequests: [{ id: 3, agentName: "Atlas", name: "linear", secrets: [] }] }));
  assert.deepEqual(a.actions, []);
});

test("command row shows the full command", () => {
  const [r] = needRows(proj(2, "Shop", { access: [{ id: 4, agentName: "Atlas", prefix: "rm", detail: "rm -rf build/", kind: "ask", hasShell: true }] }));
  assert.equal(r.code, "rm -rf build/");
});

test("hook request row: Approve / Decline and the exact command", () => {
  const [a] = needRows(proj(2, "Shop", { hookRequests: [{ id: 5, agentId: 1, agentName: "Atlas", hookId: null, name: "Lint", text: "npm run lint" }] }));
  assert.equal(a.key, "hk:5");
  assert.equal(a.text, "Atlas wants a hook: Lint");
  assert.equal(a.code, "npm run lint");
  assert.deepEqual(paths(a), ["/api/hook-requests/5/approve", "/api/hook-requests/5/decline"]);
  assert.equal(a.actions[0].primary, true);
  const [b] = needRows(proj(2, "Shop", { hookRequests: [{ id: 6, agentId: 1, hookId: 3, name: "Lint", text: "x" }] }));
  assert.equal(b.text, "Atlas wants to change the hook Lint");
});

import { mergeRemote, bellRows, projectLink } from "../../internal/web/static/js/needs-bell-logic.js";

test("remote needs are merged with their own keys and proxied actions", () => {
  const local = { total: 1, projects: [{ id: 3, name: "Here", needs: 1, stuck: [{ taskId: 9, ref: "T-9" }] }] };
  const listings = [
    { machine: { id: "m1", name: "Desk", url: "http://127.0.0.1:7801/" },
      data: { total: 2, projects: [{ id: 3, name: "There", needs: 2, avatar: "image:a.png",
        stuck: [{ taskId: 9, ref: "T-9" }], questions: [{ id: 5, agentId: 1, text: "Go?", options: ["Yes"] }] }] } },
    { machine: { id: "m2", name: "Off", state: "off" } },
  ];
  const all = mergeRemote(local, listings);
  assert.equal(all.total, 3);
  assert.equal(all.projects.length, 2);
  const there = all.projects[1];
  assert.equal(there.uid, "m1:3");
  assert.equal(there.avatar, "");
  const rows = bellRows(there);
  assert.equal(rows.find((r) => r.key === "m1/s:9").actions[0].path, "/api/machines/m1/api/tasks/9/nudge");
  assert.equal(rows.find((r) => r.key === "m1/q:5").answer.via, "/api/machines/m1");
  assert.equal(projectLink(there), "#/m/m1/p/3");
  assert.equal(bellRows(all.projects[0])[0].key, "s:9");
  // the same task id on both machines stays two separate rows for the toast
  const keys = needKeys(all);
  assert.ok(keys.get("3").has("s:9") && keys.get("m1:3").has("m1/s:9"));
});

test("a new remote row toasts with the machine's name, even when a local project has the same id on screen", () => {
  const before = needKeys(mergeRemote({ total: 0, projects: [] }, []));
  const after = mergeRemote({ total: 0, projects: [] },
    [{ machine: { id: "m1", name: "Desk", url: "u" }, data: { total: 1, projects: [{ id: 3, name: "Shop", stuck: [{ taskId: 1, ref: "T-1" }] }] } }]);
  assert.equal(toastFor(before, after, 3), "Shop (Desk): T-1 is stuck");
});

test("blocked command row: allow on the task, in the project, or keep blocked", () => {
  const [r] = needRows(proj(2, "Shop", { access: [{ id: 6, agentName: "Atlas", prefix: "docker", detail: "docker compose up", kind: "blocked", taskId: 9, ref: "T-9" }] }));
  assert.equal(r.text, "Atlas can't go on without docker (blocked)");
  assert.deepEqual(r.actions.map((a) => a.label), ['Allow "docker" on T-9', "Allow in project", "Keep blocked"]);
  assert.deepEqual(paths(r), ["/api/access/6/allow-task", "/api/access/6/allow-project", "/api/access/6/dismiss"]);
});

test("a remote task row opens the task inside the machine's page", () => {
  const all = mergeRemote({ total: 0, projects: [] }, [{ machine: { id: "m1", name: "Desk", url: "u" },
    data: { total: 1, projects: [{ id: 3, name: "Shop", stuck: [{ taskId: 9, ref: "T-9" }] }] } }]);
  const r = bellRows(all.projects[0]).find((x) => x.key === "m1/s:9");
  assert.equal(r.href, "#/m/m1/p/3/tasks/9");
});

test("skill problem row: one Stop per skill, Keep all; not useful = Turn off here", () => {
  const [a] = needRows(proj(2, "Shop", { skillProblems: [{ id: 5, kind: "conflict", title: "caveman and ponytail contradict each other", why: "one drops the closing line",
    skills: [{ id: 3, name: "caveman", everywhere: true }, { id: 4, name: "ponytail" }] }] }));
  assert.equal(a.key, "sk:5");
  assert.equal(a.text, "caveman and ponytail contradict each other: one drops the closing line");
  assert.deepEqual(a.actions.map((x) => [x.label, x.path, x.body]), [
    ["Stop caveman", "/api/skill-problems/5/stop", { itemId: 3 }], ["Stop ponytail", "/api/skill-problems/5/stop", { itemId: 4 }],
    ["Keep all", "/api/skill-problems/5/keep", undefined]]);
  const [b] = needRows(proj(2, "Shop", { skillProblems: [{ id: 6, kind: "unused", title: "t", why: "w", skills: [{ id: 3, name: "laravel-rules" }] }] }));
  assert.deepEqual(b.actions.map((x) => x.label), ["Turn off here", "Keep it"]);
});
