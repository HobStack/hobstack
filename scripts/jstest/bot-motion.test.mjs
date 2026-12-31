// Tests for the avatars' movement (bot-motion.js). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { newMotion, roomAt, setMotion, clickMotion, stepMotion, aimAt, pace, leadState, assistantState, signOf, waitKind, LEAN, MAD, isMad, dizzyMotion, flyMotion, spinBy, keepIn, SIGN_BOX } from "../../internal/web/static/js/bot-motion.js";

// run: the poses of a motion from time a to b (ms), 60 a second
function run(m, a, b, { aim = null, hover = false } = {}) {
  const out = [];
  for (let t = a; t <= b; t += 1000 / 60) out.push({ t, ...stepMotion(m, t, aim, hover) });
  return out;
}
const span = (poses, k) => Math.max(...poses.map((p) => p[k])) - Math.min(...poses.map((p) => p[k]));
const max = (poses, k) => Math.max(...poses.map((p) => Math.abs(p[k])));

test("under the cursor the eyes slide after it as far as the shape lets them, the body goes and turns after them", () => {
  const m = newMotion(1, 0, { tilt: -18, x: 6, y: -6 }); m.room = Array.from({ length: 32 }, (_, i) => (i === 0 ? 16 : 7));
  const p = run(m, 0, 2500, { aim: { x: 1, y: 0 }, hover: true }), end = p.at(-1);
  assert.ok(Math.abs(end.ex - 16) < 0.1, `eyes ${end.ex}`);
  assert.ok(Math.max(...p.map((q) => q.ex)) < 16.5, "they arrive softly, no springing back");
  assert.ok(Math.abs(p.find((q) => q.t > 330).ex - 16) < 1, "in a third of a second");
  assert.ok(Math.abs(end.x - 5.5) < 0.1 && Math.abs(end.rot - 5) < 0.2 && end.sx < 0.97, "the body follows");
  const half = (k) => p.find((q) => Math.abs(q[k] - p[0][k]) >= Math.abs(end[k] - p[0][k]) / 2).t;
  assert.ok(half("x") > half("ex"), "a moment later");
  assert.ok(end.ew < 0.85, "narrower near the edge, as on a ball");
  assert.ok(Math.abs(run(m, 2500, 5000, { aim: { x: 0, y: 1 }, hover: true }).at(-1).ey - 7) < 0.1, "less room below");
  assert.equal(roomAt([4, 8], 1, 0), 4); assert.equal(roomAt([4, 8], -1, 0), 8); assert.ok(Math.abs(roomAt([4, 8], 0, 1) - 6) < 1e-9);
});

test("a drawn face goes less far than the eyes", () => {
  const m = newMotion(1, 0); m.room = Array(32).fill(16); setMotion(m, "news", 0);
  assert.ok(Math.abs(run(m, 0, 3000, { aim: { x: 1, y: 0 }, hover: true }).at(-1).ex - 8) < 0.1);
});

test("idle stands perfectly still: no float, no blink, no looking around", () => {
  for (const state of ["idle", "paused"]) {
    const m = newMotion(1, 0); setMotion(m, state, 0);
    const p = run(m, 0, 30000);
    for (const k of ["x", "y", "rot", "sx", "sy", "ex", "ey", "lid"]) assert.equal(span(p, k), 0, `${state} ${k}`);
  }
});

test("at rest the head leans a little, from the first moment; looking at the cursor straightens it", () => {
  for (const state of ["idle", "paused"]) {
    const m = newMotion(1, 0); setMotion(m, state, 0);
    assert.equal(stepMotion(m, 0, null, false).rot, LEAN);
  }
  const m = newMotion(1, 0);
  assert.ok(Math.abs(run(m, 0, 2000, { aim: { x: 0, y: -1 }, hover: true }).at(-1).rot) < 0.1);
  assert.ok(Math.abs(run(m, 2000, 5000).at(-1).rot - LEAN) < 0.1, "and leans again after");
});

test("under the cursor it blinks every 3 to 6 seconds, and stops when the cursor leaves", () => {
  const m = newMotion(1, 0);
  const p = run(m, 0, 30000, { hover: true, aim: { x: 0, y: 0 } });
  const n = p.filter((q, i) => i && q.lid < 0.5 && p[i - 1].lid >= 0.5).length;
  assert.ok(n >= 4 && n <= 14, String(n));
  run(m, 30000, 31000);
  assert.ok(run(m, 31000, 60000).every((q) => q.lid === 1));
});

test("thinking looks up from side to side and sways, working reads left and right and bounces; both blink", () => {
  const think = newMotion(1, 0); setMotion(think, "thinking", 0);
  const p = run(think, 1000, 5000);
  assert.ok(p.slice(60).every((q) => q.ey < -2));
  assert.ok(span(p, "ex") > 10 && span(p, "rot") > 12);
  const work = newMotion(1, 0); setMotion(work, "working", 0);
  const w = run(work, 1000, 5000);
  assert.ok(Math.min(...w.map((q) => q.ex)) < -3 && Math.max(...w.map((q) => q.ex)) > 3);
  assert.ok(span(w, "y") > 5 && span(w, "x") > 3 && span(w, "sy") > 0.06);
  for (const m of [think, work]) assert.ok(run(m, 5000, 12000).some((q) => q.lid < 0.5));
  // smooth: at 60 frames a second no part goes far from one to the next (a shape is 100 wide)
  for (const q of [p, w]) for (const [k, most] of Object.entries({ x: 0.8, y: 0.8, ex: 1.2, ey: 0.8, rot: 1.2 }))
    assert.ok(q.every((v, i) => i < 2 || Math.abs(v[k] - q[i - 1][k]) <= most), k);
});

test("needs you hops once, then only keeps its head tilted", () => {
  const m = newMotion(1, 0); setMotion(m, "needs", 1000);
  const p = run(m, 1000, 30000);
  assert.ok(p.filter((q) => q.t < 1700).some((q) => q.y < -8));
  const later = p.filter((q) => q.t > 4000);
  assert.ok(span(later, "y") === 0 && span(later, "rot") < 0.01);
  assert.ok(p.at(-1).rot > LEAN + 3, "more than at rest");
  assert.ok(p.every((q) => q.face === "wow"), "surprised for as long as it waits");
  assert.ok(run(m, 30000, 31000, { hover: true, aim: { x: 1, y: 0 } }).at(-1).ex > 5, "and still looks at the cursor");
  setMotion(m, "idle", 31000); assert.equal(run(m, 31000, 31100).at(-1).face, "eyes");
});

test("news: a hop, then a big smile with the head to the other side, still; it goes once it was read", () => {
  const m = newMotion(1, 0);
  setMotion(m, "news", 1000);
  const p = run(m, 1000, 6000);
  assert.ok(max(p, "y") > 10, "hops");
  assert.ok(p.every((q) => q.face === "hey"));
  assert.ok(p.at(-1).rot < -4);
  assert.equal(pace(m, 6000), Infinity, "then nothing moves");
  setMotion(m, "idle", 6000);
  assert.equal(run(m, 6000, 6100).at(-1).face, "eyes");
  const w = newMotion(1, 0); setMotion(w, "thinking", 0); setMotion(w, "news", 2000, "done");
  assert.equal(run(w, 2000, 2500).at(-1).face, "happy", "right after its answer: first glad it is done");
  assert.equal(run(w, 2500, 5000).at(-1).face, "hey");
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

test("paused: eyes shut; the cursor on it wakes it for as long as it stays", () => {
  const m = newMotion(1, 0); setMotion(m, "paused", 0);
  assert.ok(run(m, 0, 1000).every((q) => q.face === "shut"));
  const awake = run(m, 1000, 3000, { hover: true, aim: { x: 1, y: 0 } });
  assert.ok(awake.every((q) => q.face === "eyes") && awake.at(-1).ex > 5);
  assert.equal(run(m, 3000, 3100).at(-1).face, "shut");
});

test("a working one looks at the cursor too while it is on it", () => {
  const m = newMotion(1, 0); setMotion(m, "working", 0);
  assert.ok(run(m, 0, 3000, { hover: true, aim: { x: -1, y: 0 } }).slice(60).every((q) => q.ex < -4));
});

test("a click squashes, springs back and blinks", () => {
  const m = newMotion(1, 0); run(m, 0, 500); clickMotion(m, 500);
  const p = run(m, 500, 1600);
  assert.ok(Math.min(...p.map((q) => q.sy)) < 0.88 && Math.max(...p.map((q) => q.sy)) > 1.02);
  assert.ok(p.slice(0, 15).some((q) => q.lid < 0.5));
  assert.ok(Math.abs(p.at(-1).sy - 1) < 0.02);
});

test("a long pause between frames does not throw it away", () => {
  const m = newMotion(1, 0); stepMotion(m, 0, null, false);
  const p = stepMotion(m, 600000, { x: 1, y: 1 }, false);
  for (const v of Object.values(p)) if (typeof v === "number") assert.ok(Math.abs(v) < 50);
});

test("aimAt: the direction, weaker when the cursor is over it", () => {
  assert.deepEqual(aimAt(0, 0, 1000, 0), { x: 1, y: 0 });
  assert.ok(aimAt(0, 0, 20, 0).x < 0.3);
  assert.equal(aimAt(0, 0, 30, 0, 30).x, 1); // at the edge of a small tab
  assert.deepEqual(aimAt(5, 5, 5, 5), { x: 0, y: 0 });
});

test("pace: no frames at all when it stands still, full speed only for what moves fast", () => {
  const m = newMotion(1, 0); run(m, 0, 100); assert.equal(pace(m, 100), Infinity);
  run(m, 100, 2000, { hover: true, aim: { x: 1, y: 1 } }); assert.ok(pace(m, 2000) < 50, "the cursor is on it");
  run(m, 2000, 2050); assert.equal(pace(m, 2050), 0, "goes back");
  const p = run(m, 2050, 6000).at(-1); assert.equal(pace(m, 6000), Infinity);
  assert.ok(Math.abs(p.ex) + Math.abs(p.x) + Math.abs(p.rot - LEAN) < 0.1, "back in its place");
  clickMotion(m, 6000); assert.equal(pace(m, 6010), 0);
  const w = newMotion(1, 0); setMotion(w, "working", 0); assert.equal(pace(w, 100), 0); assert.equal(pace(w, 5000), 0);
  const n = newMotion(1, 0); setMotion(n, "needs", 0); assert.equal(pace(n, 300), 0); run(n, 0, 6000); assert.equal(pace(n, 6000), Infinity);
});

test("what a lead and the assistant are doing", () => {
  const p = { status: "Idle" };
  assert.equal(leadState(p, {}, 0), "idle");
  assert.equal(leadState(p, { doing: "task" }, 0), "working");
  assert.equal(leadState(p, { doing: "chat" }, 0), "thinking");
  assert.equal(leadState(p, { doing: "task" }, 2), "working", "work shows before what waits on the user");
  // the lead gave the task to its team: it works too; the others show only their own run
  const team = { status: "Running", team: [{ isRoot: true }, { doing: "task" }, {}] };
  assert.equal(leadState(team, team.team[0], 1), "working");
  assert.equal(leadState(team, team.team[2], 0), "idle");
  assert.equal(leadState(p, { isRoot: true }, 1), "needs");
  assert.equal(leadState(p, { unread: "Done" }, 1), "needs");
  assert.equal(leadState({ status: "Paused" }, { unread: "Done" }, 0), "news");
  assert.equal(leadState(team, { ...team.team[0], unread: "Done" }, 0), "working", "told when its team is done");
  assert.equal(leadState({ status: "Paused" }, {}, 0), "paused");
  assert.equal(leadState({ status: "Paused" }, { doing: "chat" }, 0), "thinking");
  assert.equal(leadState({ status: "Paused" }, {}, 1), "needs");
  assert.equal(assistantState({ working: true }), "thinking");
  assert.equal(assistantState({}), "idle");
  assert.equal(assistantState(null), "idle");
  assert.equal(assistantState({ unread: true }), "news");
  assert.equal(assistantState({ working: true, unread: true }), "thinking");
});

test("clicked five times quickly it gets mad: it shakes its head at more clicks, then calms down", () => {
  const m = newMotion(1, 0);
  for (let i = 0; i < 4; i++) assert.equal(clickMotion(m, i * 200), false);
  assert.equal(clickMotion(m, 800), true);
  assert.ok(isMad(m, 900));
  assert.equal(run(m, 800, 2500).at(-1).face, "mad");
  assert.ok(pace(m, 2500) < MAD, "it wakes to calm down");
  assert.equal(clickMotion(m, 3000), false);
  assert.ok(span(run(m, 3000, 3400), "x") > 4, "no, no");
  assert.ok(!isMad(m, 800 + MAD));
  assert.equal(run(m, 3400, 800 + MAD + 100).at(-1).face, "eyes");
  const slow = newMotion(1, 0);
  for (let i = 0; i < 12; i++) assert.equal(clickMotion(slow, i * 900), false, "slow clicks are fine");
});

test("dragged in circles or shaken: dizzy; along a line, in a curve, moved there and back: not", () => {
  const drag = (at, ms = 2000) => { const s = {}; let n = 0; for (let i = 0; i <= 120; i++) { const [x, y] = at(i / 120); if (spinBy(s, x, y, (i / 120) * ms)) n++; } return n; };
  const round = (turns) => (u) => [Math.cos(u * turns * 2 * Math.PI) * 80, Math.sin(u * turns * 2 * Math.PI) * 80];
  assert.ok(drag(round(3)) > 0);
  assert.ok(drag((u) => round(-3)(u)) > 0, "the other way too");
  assert.ok(drag(round(1)) > 0, "one turn is enough");
  assert.equal(drag(round(0.5)), 0, "half a turn: only a curve");
  assert.equal(drag((u) => [u * 900, u * 300]), 0);
  assert.ok(drag((u) => [Math.sin(u * 40) * 150, 0]) > 0, "shaken");
  assert.ok(drag((u) => [u * 60, Math.sin(u * 40) * 70]) > 0, "up and down, not quite straight");
  assert.equal(drag((u) => [Math.sin(u * 2 * Math.PI * 1.5) * 200, 0]), 0, "there and back");
  assert.equal(drag((u) => [Math.sin(u * 40) * 12, 0]), 0, "a trembling hand");
  assert.equal(drag((u) => [Math.sin(u * 40) * 150, 0], 15000), 0, "slowly there and back");
  assert.equal(drag(round(2), 20000), 0, "slowly");
});

test("dizzy: it sways and comes back to rest", () => {
  const m = newMotion(1, 0); dizzyMotion(m, 0);
  const p = run(m, 0, 3700);
  assert.ok(p.every((q) => q.face === "dizzy") && span(p, "rot") > 25);
  const end = run(m, 3700, 8000).at(-1);
  assert.equal(end.face, "eyes"); assert.ok(Math.abs(end.rot - LEAN) < 0.1); assert.equal(pace(m, 8000), Infinity);
});

test("the desktop icon under the cursor: a hop and happy eyes, until the cursor leaves it", () => {
  const m = newMotion(1, 0), out = [];
  for (let t = 0; t < 1500; t += 16) out.push(stepMotion(m, t, { x: 0, y: 0 }, true, true));
  assert.ok(Math.min(...out.map((p) => p.y)) < -4);
  assert.equal(out.at(-1).face, "happy");
  assert.equal(stepMotion(m, 1600, { x: 0.5, y: 0 }, true, false).face, "eyes");
});

test("whatever changes, nothing jumps: the pose goes on from where it was", () => {
  const steps = [(m, t) => setMotion(m, "thinking", t), (m, t) => setMotion(m, "working", t), (m, t) => clickMotion(m, t), (m, t) => dizzyMotion(m, t),
    (m, t) => setMotion(m, "idle", t, "failed"), (m, t) => setMotion(m, "needs", t), (m, t) => { for (let i = 0; i < 5; i++) clickMotion(m, t); },
    (m, t) => setMotion(m, "working", t), (m, t) => setMotion(m, "news", t, "done"), (m, t) => dizzyMotion(m, t), (m, t) => setMotion(m, "paused", t)];
  const m = newMotion(3, 0); let t = 0, was = stepMotion(m, 0, null, false);
  for (const [i, step] of steps.entries()) {
    t += 700 + i * 137; // in the middle of what it was doing
    for (let at = m.at + 16; at < t; at += 16) was = stepMotion(m, at, null, false);
    t = m.at + 1; step(m, t);
    const now = stepMotion(m, t, null, false);
    for (const [k, most] of Object.entries({ x: 0.6, y: 0.6, rot: 1, ex: 0.6, ey: 0.6, sx: 0.03, sy: 0.03 })) assert.ok(Math.abs(now[k] - was[k]) <= most, `step ${i}: ${k} ${was[k]} -> ${now[k]}`);
    was = now;
  }
});

test("thrown: it rolls over once, squashes on the edge and rests with no jump", () => {
  for (const [dir, wall] of [[1, true], [-1, false]]) {
    const m = newMotion(1, 0);
    for (let t = 0; t < 500; t += 16) stepMotion(m, t, null, false);
    flyMotion(m, 500, { dir, ms: 400, wall });
    let last = stepMotion(m, 500, null, false), far = 0, squash = 1;
    for (let t = 508; t < 3000; t += 8) {
      const p = stepMotion(m, t, null, false);
      const turn = ((p.rot - last.rot + 540) % 360) - 180; // a whole turn is the same picture
      assert.ok(Math.abs(turn) < 25 && Math.abs(p.sx - last.sx) < 0.09, `a jump at ${t}: ${turn}`);
      if (t < 880) { assert.equal(p.face, "happy"); assert.equal(pace(m, t), 0); far = Math.max(far, p.rot * dir); }
      else squash = Math.min(squash, wall ? p.sx : p.sy);
      last = p;
    }
    assert.ok(far > 280, "it does not roll");
    assert.ok(squash < 0.9, "no squash");
    assert.ok(Math.abs(last.rot - LEAN) < 1 && last.face === "eyes" && pace(m, 3000) === Infinity);
  }
});

test("one sign at a time, the most urgent, with its own face", () => {
  const root = { isRoot: true, lastRun: "failed", unread: "Done" };
  assert.equal(leadState({ openQuestions: 2 }, root, 2), "asks");
  assert.equal(leadState({ openQuestions: 2 }, root, 3), "needs", "something else waits too");
  assert.equal(leadState({ status: "Paused", usage: { waiting: true } }, root, 1), "paused", "the limit ends by itself");
  assert.equal(leadState({ status: "Paused" }, root, 0), "hurt");
  assert.equal(leadState({}, { ...root, doing: "task" }, 0), "working", "it tries again");
  assert.equal(waitKind({ openQuestions: 0 }, 0), "");
  assert.equal(signOf("asks", "ask"), "query");
  assert.equal(signOf("asks", "mad"), "");
  assert.equal(signOf("paused", "eyes"), "", "awake under the cursor");
  assert.equal(signOf("news", "hey"), "");
});

test("the assistant: a question before a suggestion before plain news", () => {
  assert.equal(assistantState({ unread: true, nudge: { idea: true, question: true } }), "asks");
  assert.equal(assistantState({ unread: true, nudge: { idea: true } }), "idea");
  assert.equal(assistantState({ unread: true, nudge: null }), "news");
  assert.equal(assistantState({ unread: true, error: "x" }), "hurt");
  assert.equal(assistantState({ working: true, error: "x" }), "thinking");
});

test("a sign stays whole in the desktop icon's window, however the head is tilted", () => {
  const room = 15, near = 1e-6;
  const drawn = (p, x, y) => { // what bot-live.js paint does to a point
    const sx = 50 + p.sx * (x - 50), sy = 90 + p.sy * (y - 90), a = (p.rot * Math.PI) / 180;
    return [p.x + 50 + (sx - 50) * Math.cos(a) - (sy - 62) * Math.sin(a), p.y + 62 + (sx - 50) * Math.sin(a) + (sy - 62) * Math.cos(a)];
  };
  for (const [kind, [l, t, r, b]] of Object.entries(SIGN_BOX)) {
    for (const rot of [-30, -24, -14, 0, 14, 24, 30]) for (const y of [0, -9]) {
      const p = { x: 0, y, rot, sx: 1.04, sy: 0.96 }, by = keepIn([l, t, r, b], p, room);
      for (const [x0, y0] of [[l, t], [r, t], [l, b], [r, b]]) {
        const [px, py] = drawn(p, x0 + by.x, y0 + by.y);
        assert.ok(px >= -room - near && py >= -room - near, `${kind} at ${rot}: ${px} ${py}`);
      }
    }
  }
  assert.deepEqual(keepIn(SIGN_BOX.bang, { x: 0, y: 0, rot: 0, sx: 1, sy: 1 }, room), { x: 0, y: 0 }, "one that fits is left where it is");
});
