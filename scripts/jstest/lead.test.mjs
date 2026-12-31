// Tests for the assistant layout's rules (lead-logic.js). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { leadsOf, leadFor, leadTabId, parseLeadTab, leadTabs, leadAddress, plusChoices, homeHash, currentLeadTab } from "../../internal/web/static/js/lead-logic.js";

const agent = (id, name, isRoot = false) => ({ id, name, isRoot });
const shop = { id: 3, name: "Storefront", team: [agent(8, "Juno"), agent(7, "Orion", true)] };
const two = { id: 4, name: "Docs", team: [agent(20, "Quill", true), agent(21, "Iris", true)] };
const none = { id: 5, name: "Empty", team: [agent(30, "Loose")] };
const projects = [shop, two, none];

test("the leads are the agents that answer to the user; the wanted one, else the first", () => {
  assert.deepEqual(leadsOf(two).map((a) => a.id), [20, 21]);
  assert.equal(leadFor(two, 21).name, "Iris");
  assert.equal(leadFor(two, 8).name, "Quill");
  assert.equal(leadFor(none, 30), null);
  assert.equal(leadFor(undefined, 1), null);
});

test("a lead's tab id", () => {
  assert.equal(leadTabId(3, 7), "3/7");
  assert.deepEqual(parseLeadTab("3/7"), { pid: 3, agentId: 7 });
  for (const id of [3, "ab12:3", "3/", "/7", null]) assert.equal(parseLeadTab(id), null);
});

test("the tabs become the leads' tabs, without doubles; the other machines' stay", () => {
  assert.deepEqual(leadTabs([3, "ab:9", 4, 5], projects), ["3/7", "ab:9", "4/20", 5]);
  assert.deepEqual(leadTabs(["3/99", "3/7", "4/21", "4/20"], projects), ["3/7", "4/21", "4/20"]); // 99 is gone
  assert.deepEqual(leadTabs(["5/30", "77/1"], projects), [5, "77/1"]); // no lead left; a project not read yet waits
});

const at = (hash, prev, more = {}) => leadAddress(hash, prev, { assistant: true, projects, last: {}, ...more });

test("a project opens on its lead's chat", () => {
  assert.equal(at("#/p/3", "#/"), "#/p/3/chat/7");
  assert.equal(at("#/p/3/", ""), "#/p/3/chat/7");
  assert.equal(at("#/p/4", "#/", { last: { 4: 21 } }), "#/p/4/chat/21");
  assert.equal(at("#/p/4/chat", "#/p/4/files", { last: { 4: 21 } }), "#/p/4/chat/21");
  assert.equal(at("#/p/5", "#/"), "#/p/5/tasks"); // nobody to talk to: the board
  assert.equal(at("#/p/5/chat", "#/"), "#/p/5/tasks");
  for (const h of ["#/", "#/kai", "#/p/3/tasks", "#/p/3/files", "#/p/3/edit?tab=team", "#/p/3/tasks/recurring/5", "#/p/3/chat/8", "#/m/ab/p/3"]) assert.equal(at(h, "#/"), "", h);
});

test("a task opens over the chat, except from the project's own board", () => {
  assert.equal(at("#/p/3/tasks/12", "#/"), "#/p/3/chat/7?task=12");
  assert.equal(at("#/p/3/tasks/12", ""), "#/p/3/chat/7?task=12");
  assert.equal(at("#/p/3/tasks/12", "#/p/4/tasks"), "#/p/3/chat/7?task=12");
  for (const prev of ["#/p/3/tasks", "#/p/3/tasks/11", "#/p/3/tasks/recurring/5"]) assert.equal(at("#/p/3/tasks/12", prev), "", prev);
  assert.equal(at("#/p/3/tasks/12", "#/p/3/chat/8"), "#/p/3/chat/8?task=12"); // the agent already on screen
  assert.equal(at("#/p/3/tasks/12", "#/p/3/chat/8?task=11"), "#/p/3/chat/8?task=12");
  assert.equal(at("#/p/5/tasks/12", "#/"), "");
});

test("the board layout: only an open chat keeps its tasks over it", () => {
  const board = { assistant: false, projects: null };
  assert.equal(at("#/p/3", "#/", board), "");
  assert.equal(at("#/p/3/tasks/12", "#/", board), "");
  assert.equal(at("#/p/3/tasks/12", "#/p/3/chat/8", board), "#/p/3/chat/8?task=12");
});

test("a project the list does not have yet asks for the list", () => {
  assert.equal(at("#/p/9", "#/"), null);
  assert.equal(at("#/p/3", "#/", { projects: null }), null);
  assert.equal(at("#/p/9/tasks/1", "#/"), null);
});

test("+ lists the leads, the recent projects first", () => {
  const rows = plusChoices(projects, [4, 3]);
  assert.deepEqual(rows.map((r) => [r.id, r.name, r.role]), [["4/20", "Quill", "Docs"], ["4/21", "Iris", "Docs"], ["3/7", "Orion", "Storefront"], [5, "Empty", "no lead"]]);
  assert.equal(rows[0].project, two);
});

test("where HobStack opens", () => {
  assert.equal(homeHash(true), "#/kai");
  assert.equal(homeHash(false), "#/");
});

import { projectLink } from "../../internal/web/static/js/needs-logic.js";
import { pageKey } from "../../internal/web/static/js/onboarding-logic.js";
import { pageContext } from "../../internal/web/static/js/assistant-logic.js";

test("a project that needs the user opens as they work; the chat page has no tip and Kai knows who is on it", () => {
  assert.equal(projectLink({ id: 3 }), "#/p/3");
  assert.equal(pageKey("#/p/3/chat/7"), null);
  const ctx = pageContext("#/p/3/chat/7?task=12", { project: { id: 3, name: "Storefront" }, agent: { name: "Orion" } });
  assert.match(JSON.stringify(ctx), /"chat"/);
  assert.match(JSON.stringify(ctx), /Orion/);
});

test("the current tab: the agent in the address, else the lead last talked to; known before the list is read", () => {
  const cur = (hash, list = projects, last = {}, ids = []) => currentLeadTab(hash, list, last, ids);
  assert.equal(cur("#/p/4/chat/20", projects, { 4: 21 }), "4/20"); // another window talked to 21 meanwhile
  assert.equal(cur("#/p/4/files", projects, { 4: 21 }), "4/21");
  assert.equal(cur("#/p/3/chat/8"), "3/7"); // not a lead: its lead's tab
  assert.equal(cur("#/p/5/tasks"), 5);
  // after a reload the list is not there yet: no new tab beside the one the project already has
  assert.equal(cur("#/p/4/chat/21", null, {}, ["3/7", "4/20", "4/21"]), "4/21");
  assert.equal(cur("#/p/3/chat/8", null, {}, ["3/7"]), "3/7");
  assert.equal(cur("#/p/3/files", null, {}, ["4/20", "3/7"]), "3/7");
  assert.equal(cur("#/p/4/files", null, { 4: 21 }, ["4/20", "4/21"]), "4/21");
  assert.equal(cur("#/p/9/files", null, {}, ["3/7"]), 9);
  assert.equal(cur("#/kai"), null);
});
