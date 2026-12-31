// Tests for what waits on the user in every project (needs-logic.js). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { chatNeeds, needRows, needKeys, toastFor, mergeRemote, projectLink, waitingProjects, proposalKey } from "../../internal/web/static/js/needs-logic.js";

const empty = { questions: [], stuck: [], access: [], agentRequests: [], mcpRequests: [], modRequests: [], workRequests: [], fillIns: [], libraryProposals: [], accountError: "" };
const proj = (id, name, extra) => ({ id, name, agents: [{ id: 1, name: "Atlas" }], ...empty, ...extra });
const line = (extra) => { const [r] = needRows(proj(2, "Shop", extra)); return [r.key, r.text, r.href]; };
const stuck = (...ids) => ({ stuck: ids.map((id) => ({ taskId: id, ref: `T-${id}` })) });

test("one line per item; the ones about a task open its window", () => {
  assert.deepEqual(line({ workRequests: [{ id: 7, fromProject: "Billing", title: "Add /export" }] }), ["w:7", "Billing asks for work: Add /export", undefined]);
  assert.deepEqual(line({ access: [{ id: 4, agentName: "Atlas", prefix: "git push", kind: "ask", taskId: 9 }] }), ["a:4", "Atlas wants to run git push", "#/p/2/tasks/9"]);
  assert.deepEqual(line({ access: [{ id: 5, agentName: "Atlas", prefix: "data", kind: "danger", danger: "Resets a database", effect: "Empties shop", taskId: 9 }] }), ["a:5", "Atlas wants your OK: Empties shop", "#/p/2/tasks/9"]);
  assert.deepEqual(line({ access: [{ id: 6, agentName: "Atlas", prefix: "docker", kind: "blocked", taskId: 9 }] }), ["a:6", "Atlas can't go on without docker (blocked)", "#/p/2/tasks/9"]);
  assert.deepEqual(line({ access: [{ id: 5, agentName: "Atlas", tool: "WebFetch" }] }), ["a:5", "Atlas was denied WebFetch", undefined]);
  assert.deepEqual(line({ questions: [{ id: 11, agentId: 1, text: "Which DB?" }] }), ["q:11", "Atlas asks: Which DB?", undefined]);
  assert.equal(line({ questions: [{ id: 11, agentId: 1, text: "**Which `my_db`?**\n\n- **Fast:** 2 * 3 * 4\n## See [the docs](https://x.y)" }] })[1], "Atlas asks: Which my_db? Fast: 2 * 3 * 4 See the docs");
  assert.deepEqual(line({ questions: [{ id: 12, agentId: 1, text: "Which DB?", taskId: 9 }] }), ["q:12", "Atlas asks: Which DB?", "#/p/2/tasks/9"]);
  assert.deepEqual(line({ fillIns: [{ taskId: 4, number: 4, open: 1 }] }), ["f:4", "T-4 has steps for you", "#/p/2/tasks/4"]);
  assert.deepEqual(line({ hookRequests: [{ id: 5, agentId: 1, agentName: "Atlas", hookId: null, name: "Lint" }] }), ["hk:5", "Atlas wants a hook: Lint", undefined]);
  assert.deepEqual(line({ hookRequests: [{ id: 6, agentId: 1, hookId: 3, name: "Lint" }] }), ["hk:6", "Atlas wants to change the hook Lint", undefined]);
});

test("the account comes first", () => {
  const rows = needRows(proj(2, "Shop", { ...stuck(8), accountError: "401", accountName: "Work" }));
  assert.deepEqual(rows.map((r) => r.key), ["c:2", "s:8"]);
  assert.equal(rows[0].text, "Claude account Work failed");
});

test("a usage limit counts only while the team waits for it", () => {
  const usage = { waiting: true, accountName: "Default" };
  assert.match(line({ usage })[1], /^Claude usage limit on Default/);
  assert.equal(needRows(proj(2, "Shop", { usage: { ...usage, waiting: false } })).length, 0);
});

const resp = (...projects) => ({ total: 0, projects });

test("the toast: only what is new, in a project that is not on screen", () => {
  const shop = resp(proj(2, "Shop", stuck(8)));
  assert.equal(toastFor(null, shop, 0), null); // the first read
  assert.equal(toastFor(needKeys(resp()), shop, 2), null); // on screen
  const more = resp(proj(2, "Shop", { ...stuck(8), workRequests: [{ id: 7, fromProject: "Billing", title: "Add /export" }] }));
  assert.deepEqual(toastFor(needKeys(shop), more, 5), { text: "Shop: Billing asks for work: Add /export", href: "#/p/2" });
  assert.equal(toastFor(needKeys(resp()), resp(proj(2, "Shop", stuck(8, 9))), 0).text, "Shop: 2 new items");
  assert.deepEqual(toastFor(needKeys(resp()), resp(proj(2, "Shop", stuck(8)), proj(3, "Blog", stuck(1))), 0), { text: "2 projects need you" });
});

test("a long command that runs for hours opens its task", () => {
  assert.deepEqual(line({ longCommands: [{ id: 3, ref: "T-9", label: "import", taskId: 9 }] }), ["lc:3", "T-9: import has been running for hours", "#/p/2/tasks/9"]);
});

const told = { notices: [{ id: 5, agentId: 1, agentName: "Atlas", text: "The image is ready" }] };
test("what a lead was asked to tell: its chat, a toast that stays, also over its own project's page", () => {
  const shop = resp(proj(2, "Shop", told));
  assert.deepEqual(line(told), ["n:5", "Atlas: The image is ready", "#/p/2/chat/1"]);
  assert.deepEqual(toastFor(needKeys(resp()), shop, 2), { text: "Shop · Atlas: The image is ready", href: "#/p/2/chat/1", stay: true });
  assert.equal(toastFor(needKeys(shop), shop, 2), null);
  assert.deepEqual(waitingProjects(shop), [{ id: 2, keys: ["n:5"], agentId: 1 }]);
});

test("a lead's unread message opens its tab, but is no Needs you row and no toast", () => {
  const shop = resp(proj(2, "Shop", { notices: [{ id: 6, agentId: 1, agentName: "Atlas", text: "Done", message: true }] }));
  assert.deepEqual(needRows(shop.projects[0]), []);
  assert.equal(toastFor(needKeys(resp()), shop, 0), null);
  assert.deepEqual(waitingProjects(shop), [{ id: 2, keys: ["n:6"], agentId: 1 }]);
});

test("another machine's projects stay apart from this computer's with the same number", () => {
  const all = mergeRemote({ total: 1, projects: [proj(3, "Here", stuck(9))] }, [
    { machine: { id: "m1", name: "Desk", url: "http://127.0.0.1:7801/" }, data: { total: 2, projects: [proj(3, "There", { ...stuck(9), avatar: "image:a.png" })] } },
    { machine: { id: "m2", name: "Off", state: "off" } },
  ]);
  assert.equal(all.total, 3);
  assert.equal(all.projects.length, 2);
  assert.equal(all.projects[1].avatar, "");
  assert.equal(projectLink(all.projects[1]), "#/m/m1/p/3");
  assert.deepEqual(waitingProjects(all), [{ id: 3, keys: ["s:9"] }, { id: "m1:3", keys: ["s:9"] }]);
  assert.deepEqual(toastFor(needKeys(resp()), { projects: [all.projects[1]] }, 3), { text: "There (Desk): Nobody is working on T-9", href: "#/m/m1/p/3" });
});

test("a project where nothing waits is not listed", () => {
  assert.deepEqual(waitingProjects(resp(proj(2, "Shop"))), []);
  assert.deepEqual(waitingProjects(null), []);
});

test("what has no task is answered in the lead's chat", () => {
  const p = { id: 7, agents: [{ id: 1, name: "Ada", isRoot: true }, { id: 2, name: "Bo", isRoot: true }, { id: 3, name: "Cy" }], accountError: "x",
    questions: [{ id: 1, agentId: 1 }, { id: 2, agentId: 2 }, { id: 3, agentId: 3, taskId: 9 }], access: [{ id: 4, agentId: 3, count: 1 }],
    hookRequests: [{ id: 5, agentId: 1, name: "Lint" }], agentRequests: [{ id: 8, leadId: 2, taskId: 9 }], workRequests: [{ id: 6, title: "x" }] };
  assert.deepEqual(chatNeeds(p, 1).map((x) => x.need), ["c:7", "q:1", "a:4", "hk:5", "w:6"]);
  assert.deepEqual(chatNeeds(p, 2).map((x) => x.need), ["c:7", "q:2", "a:4", "r:8", "w:6"]);
  // every row with no task leads to a chat that shows it
  for (const r of needRows(p)) if (!r.href) assert.ok(chatNeeds(p, r.lead || 1).some((x) => x.need === r.key), r.key);
});

test("a tool's new version has its own key and line, apart from the first proposal", () => {
  const first = { id: 4, name: "deploy-check", madeBy: "Mara" };
  assert.equal(proposalKey(first), "l:4");
  assert.equal(proposalKey({ ...first, update: { id: 9 } }), "lu:9");
});

test("a task that does not move says who has to move it", () => {
  const p = { ...proj(2, "Shop", {}), stuck: [{ taskId: 8, ref: "T-8", kind: "decision", agentName: "Atlas" }] };
  assert.equal(needRows(p)[0].text, "Atlas has not decided on T-8 yet");
});
