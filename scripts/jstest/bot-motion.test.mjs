// Tests for the avatars' movement (bot-motion.js). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { newMotion, setMotion, clickMotion, stepMotion, aimAt, isCalm, pace, leadState, assistantState } from "../../internal/web/static/js/bot-motion.js";

// run: the poses of a motion from time a to b (ms), 60 a second
function run(m, a, b, { aim = null, hover = false } = {}) {
  const out = [];
  for (let t = a; t <= b; t += 1000 / 60) out.push({ t, ...stepMotion(m, t, aim, hover) });
  return out;
}
const span = (poses, k) => Math.max(...poses.map((p) => p[k])) - Math.min(...poses.map((p) => p[k]));
const max = (poses, k) => Math.max(...poses.map((p) => Math.abs(p[k])));

test("the eyes follow the cursor, the body goes the same way about 30% as far, later", () => {
  const m = newMotion(1, 0);
  const p = run(m, 0, 2500, { aim: { x: 1, y: 0 } });
  const end = p.at(-1);
  assert.ok(end.ex > 5, `eyes ${end.ex}`);
  assert.ok(end.x / end.ex > 0.2 && end.x / end.ex < 0.4, `body ${end.x} of ${end.ex}`);
  assert.ok(end.rot > 0);
  const half = (k) => p.find((q) => q[k] >= end[k] / 2).t;
  assert.ok(half("x") > half("ex"), "the body starts later");
});

test("idle: it floats a little and blinks every 3 to 6 seconds, each bot at its own moments", () => {
  const blinks = (seed) => {
    const p = run(newMotion(seed, 0), 0, 60000);
    assert.ok(span(p, "y") > 1 && span(p, "y") < 7);
    return p.filter((q, i) => i && q.lid < 0.5 && p[i - 1].lid >= 0.5).map((q) => q.t);
  };
  const a = blinks(1), b = blinks(2);
  assert.ok(a.length >= 9 && a.length <= 28, String(a.length));
  const gaps = a.slice(1).map((t, i) => t - a[i]);
  assert.ok(gaps.every((g) => g < 6400) && gaps.every((g) => g > 2900 || g < 400), String(gaps));
  assert.notDeepEqual(a.slice(0, 3), b.slice(0, 3));
});

test("thinking looks up and aside, working reads left and right with a bob", () => {
  const think = newMotion(1, 0); setMotion(think, "thinking", 0);
  const p = run(think, 1000, 5000);
  assert.ok(p.slice(60).every((q) => q.ey < -2 && q.ex > 1));
  assert.ok(span(p, "rot") > 5);
  const work = newMotion(1, 0); setMotion(work, "working", 0);
  const w = run(work, 1000, 5000);
  assert.ok(Math.min(...w.map((q) => q.ex)) < -3 && Math.max(...w.map((q) => q.ex)) > 3);
  assert.ok(span(w, "y") > 1.5);
});

test("needs you hops at once, again later, and keeps its head tilted", () => {
  const m = newMotion(1, 0); setMotion(m, "needs", 1000);
  const p = run(m, 1000, 12000);
  assert.ok(p.filter((q) => q.t < 1700).some((q) => q.y < -8));
  assert.ok(p.filter((q) => q.t > 3000).some((q) => q.y < -8));
  assert.ok(Math.abs(p.at(-1).rot) > 4);
});

test("done: happy eyes for a moment after the work, then idle; not after a stop, a failure shakes", () => {
  const end = (last) => { const m = newMotion(1, 0); setMotion(m, "working", 0); run(m, 0, 1000); setMotion(m, "idle", 1000, last); return run(m, 1000, 4000); };
  const done = end("done");
  assert.equal(done[30].face, "happy");
  assert.equal(done.at(-1).face, "eyes");
  assert.ok(end("stopped").every((q) => q.face === "eyes"));
  const failed = end("failed");
  assert.ok(failed.every((q) => q.face === "eyes"));
  assert.ok(max(failed.filter((q) => q.t < 1500), "x") > 3 && max(failed.filter((q) => q.t > 2500), "x") < 1);
});

test("paused sleeps: eyes shut, no following, slower breath", () => {
  const m = newMotion(1, 0); setMotion(m, "paused", 0);
  const p = run(m, 1000, 6000, { aim: { x: 1, y: 1 } });
  assert.ok(p.every((q) => q.face === "shut"));
  assert.ok(max(p.slice(120), "x") < 0.5);
});

test("a click squashes, springs back and blinks; hover grows a little", () => {
  const m = newMotion(1, 0); run(m, 0, 500); clickMotion(m, 500);
  const p = run(m, 500, 1600);
  assert.ok(Math.min(...p.map((q) => q.sy)) < 0.88 && Math.max(...p.map((q) => q.sy)) > 1.02);
  assert.ok(p.slice(0, 15).some((q) => q.lid < 0.5));
  assert.ok(Math.abs(p.at(-1).sy - 1) < 0.02);
  const h = newMotion(1, 0); assert.ok(run(h, 0, 1500, { hover: true, aim: { x: 1, y: 0 } }).at(-1).sx > 1.04);
});

test("a long pause between frames does not throw it away", () => {
  const m = newMotion(1, 0); stepMotion(m, 0, null, false);
  const p = stepMotion(m, 600000, { x: 1, y: 1 }, false);
  for (const v of Object.values(p)) if (typeof v === "number") assert.ok(Math.abs(v) < 50);
});

test("aimAt: the direction, weaker when the cursor is over it", () => {
  assert.deepEqual(aimAt(0, 0, 1000, 0), { x: 1, y: 0 });
  assert.ok(aimAt(0, 0, 20, 0).x < 0.3);
  assert.deepEqual(aimAt(5, 5, 5, 5), { x: 0, y: 0 });
});

test("isCalm: only the breath is left, so fewer frames are enough", () => {
  const m = newMotion(1, 0); run(m, 0, 2000);
  assert.equal(isCalm(m, 2000), true);
  clickMotion(m, 2000); assert.equal(isCalm(m, 2010), false);
  const w = newMotion(1, 0); setMotion(w, "working", 0); assert.equal(isCalm(w, 9000), false);
  // needs you: calm between two hops, never during one
  const n = newMotion(1, 0); setMotion(n, "needs", 0);
  let calm = 0, hops = 0;
  for (let t = 0; t < 20000; t += 1000 / 60) {
    const p = stepMotion(n, t, null, false);
    if (isCalm(n, t)) { calm++; assert.ok(p.y > -4, `calm while hopping at ${t}`); } else if (p.y < -8) hops++;
  }
  assert.ok(calm > 600 && hops > 20, `${calm} ${hops}`);
});

test("pace: full speed only for what moves fast", () => {
  const m = newMotion(1, 0); run(m, 0, 2000); assert.equal(pace(m, 2000), 60);
  clickMotion(m, 2000); assert.equal(pace(m, 2010), 0);
  const w = newMotion(1, 0); setMotion(w, "working", 0); assert.equal(pace(w, 100), 0); assert.equal(pace(w, 5000), 28);
});

test("what a lead and the assistant are doing", () => {
  const p = { status: "Idle" };
  assert.equal(leadState(p, {}, 0), "idle");
  assert.equal(leadState(p, { doing: "task" }, 0), "working");
  assert.equal(leadState(p, { doing: "chat" }, 0), "thinking");
  assert.equal(leadState(p, { doing: "task" }, 2), "needs");
  assert.equal(leadState({ status: "Paused" }, {}, 0), "paused");
  assert.equal(leadState({ status: "Paused" }, { doing: "chat" }, 0), "thinking");
  assert.equal(leadState({ status: "Paused" }, {}, 1), "needs");
  assert.equal(assistantState({ working: true }), "thinking");
  assert.equal(assistantState({}), "idle");
  assert.equal(assistantState(null), "idle");
});
