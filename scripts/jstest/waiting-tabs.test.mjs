// Tests for the tabs of the projects that wait on the user without being open (project-tabs-logic.js waitingTabs).
import test from "node:test";
import assert from "node:assert/strict";
import { waitingTabs, workTabs, pinnedFirst } from "../../internal/web/static/js/project-tabs-logic.js";

const waiting = [{ id: 2, keys: ["q:1"] }, { id: 3, keys: ["s:4", "s:5"] }, { id: "m1:3", keys: ["q:9"] }];

test("only the projects with no tab of their own", () => {
  assert.deepEqual(waitingTabs([3], waiting), [2, "m1:3"]);
  assert.deepEqual(waitingTabs([], []), []);
});

test("with leads: a lead's tab stands for its project, the new ones become leads", () => {
  assert.deepEqual(waitingTabs(["2/7"], waiting, { tabOf: (id) => (id === 3 ? "3/12" : id) }), ["3/12", "m1:3"]);
});

test("a lead with something to tell gets its own tab, also beside another lead of the project", () => {
  const tabOf = (id, agentId) => `${id}/${agentId || 7}`;
  const w = [{ id: 2, keys: ["n:5"], agentId: 9 }];
  assert.deepEqual(waitingTabs(["2/7"], w, { tabOf }), ["2/9"]);
  assert.deepEqual(waitingTabs(["2/9"], w, { tabOf }), []);
  assert.deepEqual(waitingTabs([2], w), [], "a project's own tab shows it");
});

test("a closed one stays away until something new waits there", () => {
  assert.deepEqual(waitingTabs([], waiting, { away: { 2: ["q:1"], 3: ["s:4"] } }), [3, "m1:3"]);
});

test("work given by the assistant opens tabs at the end; over the limit the oldest leave, not the current one", () => {
  assert.deepEqual(workTabs([1, 2], [3], { max: 8 }), [1, 2, 3]);
  assert.deepEqual(workTabs([1, 2], [2], { max: 8 }), [1, 2]);
  assert.deepEqual(workTabs([1, 2, 3], [4], { max: 3, current: 1 }), [1, 3, 4]);
  assert.deepEqual(workTabs([1], [2, 3], { max: 2, current: 1 }), [1, 2, 3], "all of them needed: over the limit for now");
});

test("pinned tabs come first, in the order they were pinned; the rest keep theirs", () => {
  assert.deepEqual(pinnedFirst([1, 2, "3/7", 4], ["3/7", 2]), ["3/7", 2, 1, 4]);
  assert.deepEqual(pinnedFirst([1, 2], [9]), [1, 2], "a pin whose tab is gone counts for nothing");
});

test("pinned tabs do not leave for a new one and do not count toward the limit", () => {
  assert.deepEqual(workTabs([1, 2, 3], [4], { max: 2, pinned: [1] }), [1, 3, 4]);
  assert.deepEqual(workTabs([1, 2], [3], { max: 1, pinned: [1, 2] }), [1, 2, 3]);
});
