import { test } from "node:test";
import assert from "node:assert/strict";
import { STEPS, stepAt, sampleProject, pageOf, zoneValue, withZone, zonesOf } from "../../internal/web/static/js/setup-logic.js";
import { ZONES } from "../../internal/web/static/js/theme-logic.js";

const step = (key) => STEPS.find((s) => s.key === key);
const sakura = { active: { slug: "sakura", manifest: { layout: { nav: "rail", board: "list" } } }, overrides: { card: "large" } };

test("every layout zone has its place in the setup, once", () => {
  assert.deepEqual(STEPS.flatMap((s) => s.zones || []).sort(), Object.keys(ZONES).sort());
});

test("the saved step, broken values included", () => {
  assert.deepEqual([null, "0", "3", "99", "-1", "x", "1.5"].map(stepAt), [0, 0, 3, 0, 0, 0, 0]);
});

test("the page behind each step", () => {
  const project = { id: 4 };
  assert.equal(pageOf(step("work"), { assistant: true, project }), "#/kai");
  assert.equal(pageOf(step("work"), { assistant: false, project }), "#/p/4/tasks");
  assert.equal(pageOf(step("board"), { assistant: true, project }), "#/p/4/tasks");
  assert.equal(pageOf(step("projects"), { project }), "#/");
  assert.equal(pageOf(step("board"), { project: null }), "#/");
  assert.equal(sampleProject([{ id: 1, team: [{}] }, { id: 2, name: "HobStack - Creator" }]).id, 2);
  assert.equal(sampleProject([]), null);
});

test("a pick is an override only when the theme says otherwise", () => {
  assert.equal(zoneValue(sakura, "nav"), "rail");
  assert.equal(zoneValue(sakura, "card"), "large");
  assert.equal(zoneValue({ overrides: { nav: "bogus" } }, "nav"), "top");
  assert.deepEqual(withZone(sakura, "nav", "side"), { card: "large", nav: "side" });
  assert.deepEqual(withZone({ ...sakura, overrides: { nav: "side" } }, "nav", "rail"), {});
});

test("the menu and the logo are asked only where they show", () => {
  const nav = (v) => zonesOf(step("nav"), { overrides: { nav: v } });
  assert.deepEqual([nav("top"), nav("side"), nav("rail")], [["nav", "brand"], ["nav", "menu", "brand"], ["nav", "menu"]]);
});
