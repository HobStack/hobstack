// Tests for the tabs of the projects that wait on the user without being open (project-tabs-logic.js waitingTabs).
import test from "node:test";
import assert from "node:assert/strict";
import { waitingTabs } from "../../internal/web/static/js/project-tabs-logic.js";

const waiting = [{ id: 2, keys: ["q:1"] }, { id: 3, keys: ["s:4", "s:5"] }, { id: "m1:3", keys: ["q:9"] }];

test("only the projects with no tab of their own", () => {
  assert.deepEqual(waitingTabs([3], waiting), [2, "m1:3"]);
  assert.deepEqual(waitingTabs([], []), []);
});

test("with leads: a lead's tab stands for its project, the new ones become leads", () => {
  assert.deepEqual(waitingTabs(["2/7"], waiting, { tabOf: (id) => (id === 3 ? "3/12" : id) }), ["3/12", "m1:3"]);
});

test("a closed one stays away until something new waits there", () => {
  assert.deepEqual(waitingTabs([], waiting, { away: { 2: ["q:1"], 3: ["s:4"] } }), [3, "m1:3"]);
});
