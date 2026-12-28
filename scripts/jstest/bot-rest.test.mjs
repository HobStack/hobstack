// How each avatar stands at rest (bot-logic.js restOf). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { SHAPES, SOFT_COLORS, restOf } from "../../internal/web/static/js/bot-logic.js";
import { newMotion, stepMotion, pace } from "../../internal/web/static/js/bot-motion.js";

const all = SHAPES.flatMap((shape) => SOFT_COLORS.map((body) => restOf({ shape, body })));

test("every avatar leans clearly and looks aside, both ways, and hardly two alike", () => {
  for (const r of all) {
    assert.ok(Math.abs(r.tilt) >= 9 && Math.abs(r.tilt) <= 19, JSON.stringify(r));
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
