// Tests for the user's own avatar shapes (shape-logic.js). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { matrixOf, mul, pathOf, cssRules, guessRoles, eyeCenters, buildShape, boxUnder, problemOf, nameOf, DRAWN } from "../../internal/web/static/js/shape-logic.js";

const near = (a, b) => a.forEach((v, i) => assert.ok(Math.abs(v - b[i]) < 1e-6, `${a} != ${b}`));
const part = (box, fill, more = {}) => ({ d: "M0 0h1v1z", m: [1, 0, 0, 1, 0, 0], fill, stroke: "", box, ...more });

test("transforms become one matrix, in their order", () => {
  near(matrixOf("translate(10 20) scale(2)"), [2, 0, 0, 2, 10, 20]);
  near(matrixOf("scale(0.0087,-0.0087)"), [0.0087, 0, 0, -0.0087, 0, 0]);
  near(matrixOf("rotate(90 10 10)"), [0, 1, -1, 0, 20, 0]);
  near(matrixOf(null), [1, 0, 0, 1, 0, 0]);
  near(mul(matrixOf("translate(5)"), matrixOf("matrix(1 0 0 1 1 2)")), [1, 0, 0, 1, 6, 2]);
});

test("every kind of element becomes a path; what is not one is dropped", () => {
  const at = (o) => (k) => o[k] ?? null;
  assert.match(pathOf("circle", at({ cx: "5", cy: "6", r: "2" })), /^M3 6a2 2 0 1 0 4 0a/);
  assert.equal(pathOf("rect", at({ width: "4", height: "3" })), "M0 0h4v3h-4z");
  assert.match(pathOf("rect", at({ width: "4", height: "4", rx: "1" })), /^M1 0h2a1 1/);
  assert.equal(pathOf("polygon", at({ points: "0,0 4,0 4,4" })), "M0 0L4 0L4 4z");
  assert.equal(pathOf("path", at({ d: 'M0 0"/><script>' })), "");
  assert.equal(pathOf("image", at({ href: "http://x" })), "");
});

test("the rules of a style element", () => {
  assert.deepEqual(cssRules("/* x */ .a, .b { fill: #fff; stroke:none } svg > g { fill: red }"),
    [[".a", { fill: "#fff", stroke: "none" }], [".b", { fill: "#fff", stroke: "none" }]]);
});

test("what each part is: background, body, eyes, cheeks", () => {
  const face = () => [part([0, 0, 100, 100], "#ffffff", { plain: true }), part([10, 10, 90, 90], "#ffb340"), part([15, 0, 35, 20], "#ffb340"),
    part([25, 55, 35, 62], "#f29070"), part([65, 55, 75, 62], "#f29070"), part([32, 35, 40, 50], "#14171c"), part([60, 35, 68, 50], "#14171c")];
  assert.deepEqual(guessRoles(face(), [0, 0, 100, 100]).map((p) => p.role), ["out", "body", "body", "detail", "detail", "eyes", "eyes"]);
  // the whites stay, the pupils are the eyes
  const whites = [part([0, 0, 100, 100], "#5fd0a8"), part([20, 30, 45, 55], "#ffffff"), part([55, 30, 80, 55], "#ffffff"), part([28, 38, 38, 48], "#000000"), part([62, 38, 72, 48], "#000000")];
  assert.deepEqual(guessRoles(whites).map((p) => p.role), ["body", "detail", "detail", "eyes", "eyes"]);
  assert.deepEqual(guessRoles([part([0, 0, 9, 9], "#000000")]).map((p) => p.role), ["body"]);
  // the ones cut out of a mask are already known
  assert.deepEqual(guessRoles([part([0, 0, 9, 9], "#000000"), part([2, 2, 3, 3], "#000000", { role: "eyes" })]).map((p) => p.role), ["body", "eyes"]);
});

test("the middle of the eyes", () => {
  assert.deepEqual(eyeCenters([[60, 40, 70, 50], [30, 40, 40, 50]]), [[35, 45], [65, 45]]);
  assert.deepEqual(eyeCenters([[30, 40, 40, 50], [33, 43, 36, 46]]), [[35, 45]]);
  assert.equal(eyeCenters([[30, 40, 70, 50]]).length, 2);
});

test("a shape of any size fits the avatars' space, eyes with it", () => {
  const s = buildShape({ name: "Big", parts: guessRoles([part([0, 0, 1000, 2000], "#ffb340"), part([300, 500, 400, 700], "#000000"), part([600, 500, 700, 700], "#000000")]) });
  const box = boxUnder(s.parts[0].m, 0, 0, 1000, 2000);
  assert.ok(box[1] >= 0 && box[3] <= 100 && box[3] - box[1] > 85, String(box));
  assert.ok(Math.abs((box[0] + box[2]) / 2 - 50) < 0.01);
  assert.equal(s.eyeAt.length, 2);
  assert.ok(s.eyeAt[0][0] < 50 && s.eyeAt[1][0] > 50);
  assert.equal(problemOf(s), "");
});

test("without eyes of its own HobStack draws them; left out parts are gone", () => {
  const parts = [part([0, 0, 50, 50], "#ffb340", { role: "body" }), part([1, 1, 2, 2], "#ffffff", { role: "out" }), part([5, 5, 9, 9], "#000000", { role: "eyes" })];
  const s = buildShape({ name: "x", parts, drawn: { ...DRAWN, on: true } });
  assert.deepEqual(s.parts.map((p) => p.role), ["body", "eyes", "eyes"]);
  assert.deepEqual(s.eyeAt, [[38, 45], [62, 45]]);
  assert.match(problemOf(buildShape({ name: "x", parts: [{ ...parts[0], role: "out" }] })), /body/);
  assert.match(problemOf({ ...s, name: " " }), /name/);
});

test("the name comes from the file", () => {
  assert.equal(nameOf("09-sleepy_dome.svg"), "sleepy dome");
  assert.equal(nameOf(".svg"), "My shape");
});
