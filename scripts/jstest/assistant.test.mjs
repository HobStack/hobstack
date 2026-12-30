// Tests for the assistant routing rules. Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { looksLikeSentence, pageContext, ASK_WORDS } from "../../internal/web/static/js/assistant-logic.js";

test("looksLikeSentence", () => {
  for (const s of ["how do I add a hook", "unde schimb contul?", "instalează mcp-ul gitea pe SelfAWB", "what?"]) assert.equal(looksLikeSentence(s), true, s);
  for (const s of ["SelfAWB API tests", "Fix login page", "T-9", "", "add hook now", "my API is slow today"]) assert.equal(looksLikeSentence(s), false, s);
  assert.ok(ASK_WORDS.has("poti") && ASK_WORDS.has("sterge"));
});

test("pageContext", () => {
  assert.deepEqual(pageContext("#/p/3/tasks?task=9", { project: { id: 3, name: "Atlas" }, task: { id: 90, number: 9 } }),
    { route: "#/p/3/tasks?task=9", projectId: 3, projectName: "Atlas", taskRef: "T-9", agentName: "", itemName: "", section: "tasks" });
  assert.equal(pageContext("#/quick").section, "small window on the desktop");
  assert.equal(pageContext("#/p/3/tasks/9", { task: { ref: "T-9" } }).taskRef, "T-9");
  assert.equal(pageContext("#/p/3/team/7", { agent: { name: "Rex" } }).agentName, "Rex");
  assert.equal(pageContext("#/p/3/edit?tab=mcp", {}).section, "settings/mcp");
  assert.deepEqual(pageContext("#/library/item/5", { item: { name: "gitea" } }),
    { route: "#/library/item/5", projectId: 0, projectName: "", taskRef: "", agentName: "", itemName: "gitea", section: "library/item" });
  assert.equal(pageContext("#/settings/updates", {}).section, "settings/updates");
  assert.equal(pageContext("#/", {}).section, "projects");
  assert.equal(pageContext("", undefined).route, "#/");
});

test("pageContext: old agent link and mod tab", () => {
  const a = pageContext("#/p/3/agent/7", { agent: { name: "Rex" } });
  assert.equal(a.section, "team");
  assert.equal(a.agentName, "Rex");
  assert.equal(pageContext("#/p/3/mod/hello.abc", {}).section, "mod");
});

test("splitRoutes and isRoute", async () => {
  const { splitRoutes, isRoute } = await import("../../internal/web/static/js/assistant-logic.js");
  assert.deepEqual(splitRoutes("Open #/p/3/hooks. Then add one."), ["Open ", { route: "#/p/3/hooks", label: "" }, ". Then add one."]);
  assert.deepEqual(splitRoutes("Go to [Hooks](#/p/3/hooks), then"), ["Go to ", { route: "#/p/3/hooks", label: "Hooks" }, ", then"]);
  assert.deepEqual(splitRoutes("see #/settings/assistant"), ["see ", { route: "#/settings/assistant", label: "" }]);
  assert.deepEqual(splitRoutes("Edit #/p/3/edit?tab=mcp"), ["Edit ", { route: "#/p/3/edit?tab=mcp", label: "" }]);
  assert.deepEqual(splitRoutes("no route, a #hashtag or http://x/#/a"), ["no route, a #hashtag or http://x/#/a"]);
  assert.deepEqual(splitRoutes(""), []);
  assert.equal(isRoute(" #/p/3/hooks "), true);
  assert.equal(isRoute("#/p/3/hooks and more"), false);
  assert.equal(isRoute("[x](#/p/3)"), false);
});
test("change cards: status, actions, clipped values", async () => {
  const { batchStatus, batchActions, clipValue } = await import("../../internal/web/static/js/assistant-logic.js");
  assert.deepEqual(batchStatus("proposed"), { text: "Waiting for you", tone: "wait" });
  assert.deepEqual(batchStatus("applied"), { text: "Done", tone: "done" });
  assert.equal(batchStatus("weird").tone, "off");
  assert.deepEqual(batchActions("proposed"), ["apply", "drop"]);
  assert.deepEqual(batchActions("applied"), ["undo"]);
  assert.deepEqual(batchActions("undone"), []);
  assert.deepEqual(batchActions("applied", true), []); // can't be undone
  assert.deepEqual(batchActions("proposed", true), ["apply", "drop"]);
  // a suggestion can be refused for good; a question is answered on the card
  assert.deepEqual(batchActions("proposed", true, "suggest_idea"), ["apply", "drop", "never"]);
  assert.deepEqual(batchActions("proposed", true, "ask_question"), ["drop", "never"]);
  assert.deepEqual(batchActions("applied", true, "suggest_idea"), []);
  assert.equal(batchStatus("proposed", "suggest_idea").text, "Suggestion");
  assert.equal(batchStatus("failed", "suggest_idea").text, "Failed");
  assert.deepEqual(clipValue("Go"), { short: "Go", cut: false, full: "Go" });
  const long = "word ".repeat(60);
  const c = clipValue(long, 20);
  assert.ok(c.cut && c.short.endsWith("…") && c.short.length <= 21 && c.full === long);
  assert.equal(clipValue("a\n\nb").short, "a b");
});

test("pageContext: Kai's own page", () => {
  const c = pageContext("#/kai");
  assert.equal(c.section, "kai");
  assert.equal(c.projectId, 0);
});
test("pageContext: a task open over Kai's page", () => {
  const c = pageContext("#/kai/p/3/tasks/12", { project: { name: "Fernly" }, task: { ref: "T-7" } });
  assert.deepEqual([c.section, c.projectId, c.projectName, c.taskRef], ["kai", 3, "Fernly", "T-7"]);
});

test("suggestions stay out of the chat; an accepted one leaves its summary and what still waits", async () => {
  const { openSuggestions, chatShows, madeFor } = await import("../../internal/web/static/js/assistant-logic.js");
  const b = (id, tool, status) => ({ id, tool, status });
  const batches = new Map([b(1, "suggest_idea", "proposed"), b(2, "ask_question", "proposed"), b(3, "suggest_idea", "applied"), b(4, "update_project", "applied"),
    b(5, "install_mcp", "proposed"), b(6, "create_task", "undone"), b(7, "update_project", "failed"), b(8, "update_project", "applied")].map((x) => [x.id, x]));
  assert.deepEqual(openSuggestions(batches.values()).map((x) => x.id), [2, 1]);
  const row = (batchId, about = 3) => ({ role: "batch", batchId, about, runId: "r" });
  const rows = [row(1, 0), row(3, 0), row(4), row(5), row(6), row(7), { ...row(8), runId: "other" }, row(8, 0)];
  assert.deepEqual(rows.filter((m) => chatShows(m, batches.get(m.batchId))).map((m) => m.batchId), [5, 7, 8]);
  const summary = { role: "assistant", about: 3, runId: "r" };
  assert.equal(chatShows(summary), true);
  assert.deepEqual(madeFor(summary, rows, batches).map((x) => x.id), [4, 6]);
  assert.deepEqual(madeFor({ role: "assistant", runId: "r" }, rows, batches), []);
});
