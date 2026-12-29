// How each avatar stands at rest (bot-logic.js restOf). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { roomOf, SHAPES, SOFT_COLORS, restOf } from "../../internal/web/static/js/bot-logic.js";
import { newMotion, stepMotion, pace } from "../../internal/web/static/js/bot-motion.js";

const all = SHAPES.flatMap((shape) => SOFT_COLORS.map((body) => restOf({ shape, body })));

test("every avatar leans clearly and looks aside, both ways, and hardly two alike", () => {
  for (const r of all) {
    assert.ok(Math.abs(r.tilt) >= 14 && Math.abs(r.tilt) <= 24, JSON.stringify(r));
    assert.ok(Math.abs(r.x) >= 5 && Math.abs(r.x) <= 9 && Math.abs(r.y) >= 2 && Math.abs(r.y) <= 8, JSON.stringify(r));
  }
  for (const k of ["tilt", "x"]) { const left = all.filter((r) => r[k] < 0).length / all.length; assert.ok(left > 0.4 && left < 0.6, `${k} ${left}`); }
  assert.ok(new Set(all.map((r) => JSON.stringify(r))).size > all.length * 0.97);
  assert.deepEqual(restOf({ shape: "cat", body: "#dfaa8d" }), restOf({ shape: "cat", body: "#dfaa8d" }));
});

test("it stands so without moving, looks at the cursor, and goes back", () => {
  const rest = { tilt: -14, x: 6, y: -5 }, m = newMotion(1, 0, rest);
  const at = (p) => [p.rot, p.ex, p.ey].map((v) => Math.round(v * 10) / 10);
  assert.deepEqual(at(stepMotion(m, 0, null, false)), [-14, 6, -5]);
  assert.equal(pace(m, 0), Infinity);
  let p; for (let t = 16; t < 1500; t += 16) p = stepMotion(m, t, { x: -1, y: 0 }, true);
  assert.ok(p.ex < -6);
  for (let t = 1500; t < 5000; t += 16) p = stepMotion(m, t, null, false);
  assert.deepEqual(at(p), [-14, 6, -5]);
});

test("the eyes' room: up to the edge of the shape, each way its own", () => {
  const eyes = (x, y) => y >= 45 && y < 55 && ((x >= 40 && x < 45) || (x >= 55 && x < 60));
  const wide = roomOf((x, y) => x >= 10 && x < 90 && y >= 38 && y < 80, eyes); // little room above, a lot at the sides
  const [right, down, left, up] = [0, 8, 16, 24].map((i) => wide[i]);
  assert.equal(right, 18); assert.equal(left, 18); assert.equal(down, 18);
  assert.ok(up <= 5, String(up));
  const round = (r) => roomOf((x, y) => Math.hypot(x - 50, y - 50) < r, eyes);
  assert.ok(round(24)[0] < round(30)[0] && round(30)[0] < 18);
  assert.equal(roomOf(() => true, () => false), null, "no eyes");
});
