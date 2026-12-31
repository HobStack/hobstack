// Tests for the work column of Kai's page. Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { taskOverKai, kaiTaskOf, kaiSettingsOf, kaiIdeaOf, SETTINGS_TABS, followTone, workSections, visibleRows, taskState, remoteNeeds, waitingRows, waitBarView, ROWS_SHOWN } from "../../internal/web/static/js/kai-logic.js";

const task = (id, group, extra) => ({ id, projectId: 1, ref: "T-" + id, title: "Task " + id, status: group, group, stage: "", agentName: "Nico", ...extra });
const work = (tasks) => ({ projects: [{ id: 1, name: "Fernly", avatar: "" }, { id: 2, name: "Tansy", avatar: "" }], tasks });
const needs = (projects) => ({ total: 0, projects });
const by = (list, key) => list.find((x) => x.key === key);

test("the sections, in order, with what starts folded", () => {
  const out = workSections(work([]), needs([]), 0);
  assert.deepEqual(out.map((x) => [x.key, x.label, x.folded]), [["needs", "Needs you", false], ["queued", "Queued", true],
    ["in_progress", "In progress", false], ["review", "Review", false], ["done", "Done", true]]);
  assert.ok(out.every((x) => x.rows.length === 0));
});

test("missing answers give empty sections", () => {
  assert.equal(workSections(null, null, 0).length, 5);
});

test("tasks go to their group and link to their window, with the project", () => {
  const out = workSections(work([task(7, "review"), task(8, "queued", { projectId: 2 })]), needs([]), 0);
  const [r] = by(out, "review").rows;
  assert.equal(r.href, "#/p/1/tasks/7");
  assert.equal(r.project.name, "Fernly");
  assert.equal(by(out, "queued").rows[0].project.name, "Tansy");
});

test("Needs you rows are links: the task's window, or the project", () => {
  const p = { id: 1, name: "Fernly", agents: [{ id: 3, name: "Mara" }], needs: 2, questions: [{ id: 5, agentId: 3, text: "Stripe?", taskId: null, options: [] }],
    stuck: [{ taskId: 9, ref: "T-9" }] };
  const rows = by(workSections(work([]), needs([p]), 0), "needs").rows;
  assert.deepEqual(rows.map((r) => [r.text, r.href]), [["Mara asks: Stripe?", "#/p/1/chat"], ["Nobody is working on T-9", "#/p/1/tasks/9"]]);
});

test("a blocked task that is in Needs you is not repeated", () => {
  const p = { id: 1, name: "Fernly", agents: [], stuck: [{ taskId: 9, ref: "T-9" }] };
  const tasks = [task(9, "in_progress", { status: "blocked" }), task(10, "in_progress", { status: "blocked" }), task(11, "in_progress")];
  const out = workSections(work(tasks), needs([p]), 0);
  assert.deepEqual(by(out, "in_progress").rows.map((r) => r.task.id), [10, 11]);
});

test("a working task that has a question stays in In progress", () => {
  const p = { id: 1, name: "Fernly", agents: [], stuck: [{ taskId: 9, ref: "T-9" }] };
  assert.equal(by(workSections(work([task(9, "in_progress")]), needs([p]), 0), "in_progress").rows.length, 1);
});

test("the project filter covers tasks and Needs you", () => {
  const p = (id) => ({ id, name: "P" + id, agents: [], stuck: [{ taskId: id * 10, ref: "T-1" }] });
  const out = workSections(work([task(1, "review"), task(2, "review", { projectId: 2 })]), needs([p(1), p(2)]), 2);
  assert.deepEqual(by(out, "review").rows.map((r) => r.task.id), [2]);
  assert.deepEqual(by(out, "needs").rows.map((r) => r.project.id), [2]);
});

test("20 rows, then all", () => {
  const section = { rows: Array.from({ length: 300 }, (_, i) => i) };
  assert.equal(ROWS_SHOWN, 20);
  assert.deepEqual([visibleRows(section, false).rows.length, visibleRows(section, false).more], [20, 280]);
  assert.deepEqual([visibleRows(section, true).rows.length, visibleRows(section, true).more], [300, 0]);
  assert.equal(visibleRows({ rows: [1] }, false).more, 0);
});

test("a task's state line", () => {
  assert.deepEqual(taskState(task(1, "queued", { after: ["T-5"] })), { text: "after T-5", tone: "off" });
  assert.deepEqual(taskState(task(1, "in_progress")), { text: "in progress", tone: "work" });
  assert.deepEqual(taskState(task(1, "in_progress", { status: "blocked" })), { text: "blocked", tone: "bad" });
  assert.deepEqual(taskState(task(1, "in_progress", { status: "review", stage: "Testing" })), { text: "Testing", tone: "work" });
  assert.deepEqual(taskState(task(1, "review")), { text: "in review", tone: "off" });
  assert.deepEqual(taskState(task(1, "review", { yours: true })), { text: "waits for your decision", tone: "wait" });
  assert.deepEqual(taskState(task(1, "queued")), { text: "queued", tone: "off" });
  assert.deepEqual(taskState(task(1, "done")), { text: "done", tone: "done" });
});

test("what waits on other machines", () => {
  const remote = { id: 1, name: "Far", needs: 3, agents: [], stuck: [{ taskId: 4, ref: "T-4" }], remote: { machineId: "ab", machine: "Mini" } };
  const local = { id: 1, name: "Fernly", needs: 1, agents: [], stuck: [{ taskId: 9, ref: "T-9" }] };
  assert.deepEqual(remoteNeeds(needs([local, remote])), [{ href: "#/m/ab/p/1", name: "Far", machine: "Mini", n: 3 }]);
  assert.deepEqual(remoteNeeds(null), []);
  // one line per project there, not their rows
  assert.deepEqual(by(workSections(work([]), needs([local, remote]), 0), "needs").rows.map((r) => r.text), ["Nobody is working on T-9"]);
});

test("Following comes after Needs you, only while something is followed", () => {
  const follows = [{ id: 1, kind: "task", projectId: 1, taskId: 7, title: "T-7 Search", state: "in review" },
    { id: 2, kind: "message", projectId: 2, agentId: 3, title: "add search", state: "waiting for an answer" },
    { id: 3, kind: "project", projectId: 1, title: "Fernly", state: "waiting for Start team" }];
  const out = workSections(work([]), needs([]), 0, follows);
  assert.deepEqual(out.map((x) => x.key).slice(0, 3), ["needs", "following", "queued"]);
  const rows = by(out, "following").rows;
  assert.deepEqual(rows.map((r) => [r.key, r.text, r.state, r.href, r.agentId]), [
    ["f1", "T-7 Search", "in review", "#/p/1/tasks/7", 0],
    ["f2", "add search", "waiting for an answer", "#/p/2", 3],
    ["f3", "Fernly", "waiting for Start team", "#/p/1", 0]]);
  assert.equal(rows[1].project.name, "Tansy");
  assert.deepEqual(by(workSections(work([]), needs([]), 2, follows), "following").rows.map((r) => r.id), [2]);
  assert.equal(by(workSections(work([]), needs([]), 0, []), "following"), undefined);
});

test("a follow's tone", () => {
  assert.equal(followTone("working"), "work");
  assert.equal(followTone("in review"), "wait");
  assert.equal(followTone("waiting for Start team"), "wait");
  assert.equal(followTone("blocked"), "bad");
  assert.equal(followTone("queued"), "off");
});

test("a task link opens over Kai's page", () => {
  assert.equal(taskOverKai("#/p/3/tasks/12"), "#/kai/p/3/tasks/12");
  assert.equal(taskOverKai("#/p/3/tasks/12/"), "#/kai/p/3/tasks/12");
  for (const other of ["#/p/3", "#/p/3/tasks", "#/p/3/tasks/recurring/5", "#/p/3/files", "#/m/ab/p/3/tasks/12", "https://x.y/#/p/3/tasks/12", "", null]) {
    assert.equal(taskOverKai(other), "", String(other));
  }
});
test("the task in the page's address", () => {
  assert.deepEqual(kaiTaskOf("#/kai/p/3/tasks/12"), { projectId: 3, taskId: 12 });
  assert.equal(kaiTaskOf("#/kai"), null);
  assert.equal(kaiTaskOf("#/p/3/tasks/12"), null);
});

test("an agent that works on a message, with no task, is in In progress, first", () => {
  const w = { ...work([task(7, "in_progress")]), chats: [{ agentId: 3, projectId: 2, agentName: "Atlas", text: "How does it work?" }, { agentId: 4, projectId: 1, agentName: "Mara", text: "" }] };
  const rows = by(workSections(w, needs([]), 0), "in_progress").rows;
  assert.deepEqual(rows.map((r) => [r.key, r.text]), [["c3", "How does it work?"], ["c4", "Reads its messages"], ["t7", undefined]]);
  assert.equal(rows[0].project.name, "Tansy");
  assert.deepEqual(by(workSections(w, needs([]), 1), "in_progress").rows.map((r) => r.key), ["c4", "t7"]);
});

test("a held task says that it waits for the user", () => {
  assert.deepEqual(taskState(task(1, "queued", { held: true })), { text: "waits for your OK", tone: "wait" });
  assert.equal(followTone("waits for your OK"), "wait");
});

test("a review the user decides comes first and colors its section; one at a lead does not", () => {
  const out = workSections(work([task(1, "review"), task(2, "review", { yours: true }), task(3, "queued", { held: true }), task(4, "queued")]), needs([]), 0);
  assert.deepEqual(by(out, "review").rows.map((r) => r.task.id), [2, 1]);
  assert.deepEqual(["needs", "review", "queued", "in_progress"].map((k) => by(out, k).yours), [0, 1, 1, 0]);
});

test("the line above the field: what waits on the user, each thing once", () => {
  const p = { id: 1, name: "Fernly", agents: [{ id: 3, name: "Mara" }], questions: [{ id: 5, agentId: 3, text: "Stripe?" }, { id: 6, agentId: 3, text: "Why?", taskId: 2 }] };
  const w = work([task(1, "review"), task(2, "review", { yours: true }), task(7, "review", { yours: true }), task(8, "queued", { held: true, projectId: 2 })]);
  assert.deepEqual(waitingRows(w, needs([p]), 0).map((r) => r.line), ["Mara asks: Stripe?", "Mara asks: Why?", "T-7 waits for your decision: Task 7", "T-8 waits for your OK: Task 8"]);
  const one = waitingRows(w, needs([p]), 1, new Set(["1/q:5"]));
  assert.deepEqual(one.map((r) => r.key), ["1/q:6", "t7"]);
  assert.equal(waitBarView(one, []).title, "1 thing needs you · 1 task waits for your decision");
  assert.deepEqual(waitBarView(one, ["t7"]).rows.map((r) => r.key), ["1/q:6"]);
});

test("the line above the field counts as Needs you does: every question of a task", () => {
  const q = (id) => ({ id, agentId: 3, text: "Q" + id, taskId: 1 });
  const p = { id: 1, name: "Fernly", agents: [{ id: 3, name: "Mara" }], questions: [q(5), q(6), q(7)] };
  const w = work([task(1, "in_progress"), task(2, "queued", { held: true }), task(3, "queued", { held: true })]);
  const rows = waitingRows(w, needs([p]), 1);
  assert.deepEqual(rows.map((r) => r.key), ["1/q:5", "1/q:6", "1/q:7", "t2", "t3"]);
  assert.equal(rows.filter((r) => r.wait === "needs").length, by(workSections(w, needs([p]), 1), "needs").rows.length);
  assert.equal(waitBarView(rows, []).title, "3 things need you · 2 tasks wait for your OK");
  assert.equal(waitBarView(rows, ["t2", "t3"]).title, "3 things need you");
});

test("work followed on another machine: its own row, with the page there; not in one project's list", () => {
  const follows = [{ id: 4, kind: "message", projectId: 1, agentId: 2, title: "test it", state: "waiting for an answer", machineId: "ab", machine: "Desktop", project: "HobStack" },
    { id: 5, kind: "message", projectId: 1, taskId: 8, agentId: 2, title: "test it", state: "not connected", machineId: "ab", machine: "Desktop", project: "HobStack" }];
  const rows = by(workSections(work([]), needs([]), 0, follows), "following").rows;
  assert.deepEqual(rows.map((r) => [r.project.name, r.machine, r.href, r.agentId]), [["HobStack", "Desktop", "#/m/ab/p/1/chat/2", 0], ["HobStack", "Desktop", "#/m/ab/p/1/tasks/8", 0]]);
  assert.equal(by(workSections(work([]), needs([]), 1, follows), "following"), undefined);
  assert.equal(followTone("not connected"), "wait");
});

test("the assistant's settings have an address over its page", () => {
  assert.equal(kaiSettingsOf("#/kai/settings"), "persona");
  for (const [tab] of SETTINGS_TABS) assert.equal(kaiSettingsOf(`#/kai/settings/${tab}`), tab);
  assert.equal(kaiSettingsOf("#/kai/settings/gone"), "persona"); // an unknown tab: the first one
  assert.equal(kaiSettingsOf("#/kai"), "");
  assert.equal(kaiSettingsOf("#/settings/assistant"), "");
});

test("Suggestions come right after Needs you, only while there are some, for the chosen project", () => {
  const ideas = [{ id: 9, title: "A hook", projectId: 2, projectName: "Shop" }, { id: 8, title: "Which host?", projectId: 0 }];
  const follows = [{ id: 1, projectId: 2, title: "x", state: "working" }];
  assert.deepEqual(workSections(work([]), needs([]), 0, follows, ideas).map((x) => x.key).slice(0, 3), ["needs", "ideas", "following"]);
  assert.deepEqual(by(workSections(work([]), needs([]), 1, [], ideas), "ideas").rows.map((r) => r.key), ["i8"]);
  assert.equal(by(workSections(work([]), needs([]), 0, [], []), "ideas"), undefined);
});

test("the address of one suggestion", () => {
  assert.equal(kaiIdeaOf("#/kai/ideas/12"), 12);
  for (const h of ["#/kai", "#/kai/ideas", "#/kai/ideas/x", "#/p/3/tasks/12", ""]) assert.equal(kaiIdeaOf(h), 0);
});
