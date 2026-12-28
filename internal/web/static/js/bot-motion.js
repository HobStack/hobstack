// bot-motion.js: how a live avatar moves (bot-live.js draws it). Pure: a motion is a plain object, stepMotion moves it to a
// moment and gives the pose. Units: the shape is 100 wide. No DOM; tested in scripts/jstest/bot-motion.test.mjs.
//
// States: idle (floats, follows the cursor, blinks), thinking (looks up and aside, sways), working (reads left and right, bobs),
// needs (hops, again every few seconds, head tilted), paused (asleep). Moments over them: done (happy eyes), error (a shake), click.

const EYES = { x: 7, y: 6 }; // how far the eyes go
const BODY = 0.3;            // the body goes this much of it
const HOP = 620, HOP_EVERY = 6500, DONE = 1800, ERROR = 520, CLICK = 700, BLINK = 150;
const TAU = Math.PI * 2;

// newMotion: seed = any number, so two bots never move together
export function newMotion(seed, now) {
  const m = { seed, state: "idle", since: now, moment: null, click: -Infinity, at: now, random: (Math.imul(seed + 1, 2654435761) >>> 0) || 1,
    eyes: [0, 0, 0, 0], body: [0, 0, 0, 0], tilt: [0, 0], size: [1, 0], blinks: [], hopFrom: 0 };
  m.phase = random(m) * TAU;
  m.hopFrom = 2500 + random(m) * 2500; // after the first hop, not all at once
  nextBlink(m, now);
  return m;
}

function random(m) { // a small xorshift, so a seed always gives the same life
  let r = m.random;
  r ^= r << 13; r ^= r >>> 17; r ^= r << 5;
  m.random = r >>> 0;
  return m.random / 4294967296;
}

function nextBlink(m, now) {
  const at = now + 3000 + random(m) * 3000;
  m.blinks = random(m) < 0.18 ? [at, at + 260] : [at];
}

// setMotion: what it does now. last = how its last run ended ("done", "failed", "stopped"): work that ends shows it.
export function setMotion(m, state, now, last = "") {
  if (state === m.state) return;
  const busy = m.state === "working" || m.state === "thinking";
  m.state = state;
  m.since = now;
  if (busy && state !== "working" && state !== "thinking") {
    if (last === "failed") m.moment = { kind: "error", at: now };
    else if (last === "done" && state !== "needs") m.moment = { kind: "done", at: now };
  }
}

export function clickMotion(m, now) {
  m.click = now;
  m.blinks = [now + 40];
}

// aimAt: where the cursor is from the bot, -1..1 on each axis; close to it the eyes move less
export function aimAt(cx, cy, x, y) {
  const dx = x - cx, dy = y - cy, d = Math.hypot(dx, dy);
  if (!d) return { x: 0, y: 0 };
  const k = Math.min(1, d / 120) / d;
  return { x: dx * k, y: dy * k };
}

// spring: s = [position, velocity] at i / i + half toward to, in small steps so a slow frame stays stable
function spring(s, i, half, to, k, c, dt) {
  for (let left = dt; left > 0; left -= 1 / 120) {
    const h = Math.min(left, 1 / 120);
    s[i + half] += (k * (to - s[i]) - c * s[i + half]) * h;
    s[i] += s[i + half] * h;
  }
}

// hopAt: how far it is into its round of hops (a hop, then a rest), in ms
const hopAt = (m, age) => (age + HOP_EVERY - m.hopFrom) % HOP_EVERY;
const since = (now, at, len) => { const u = (now - at) / len; return u >= 0 && u < 1 ? u : -1; };
// jelly: a squash that springs back, 0..1 in, around 0 out
const jelly = (u) => Math.exp(-5 * u) * Math.cos(u * TAU * 2.2) * (1 - u);

// stepMotion -> {x, y, rot, sx, sy: the body; ex, ey, lid (1 = open): the eyes; face: eyes | happy | shut}
export function stepMotion(m, now, aim, hover) {
  const dt = Math.min(0.1, Math.max(0, (now - m.at) / 1000));
  m.at = now;
  const t = now / 1000 + m.phase, asleep = m.state === "paused";
  if (m.moment && since(now, m.moment.at, m.moment.kind === "done" ? DONE : ERROR) < 0) m.moment = null;
  const done = m.moment?.kind === "done" ? since(now, m.moment.at, DONE) : -1;
  const error = m.moment?.kind === "error" ? since(now, m.moment.at, ERROR) : -1;

  // where it looks
  let look = { x: 0, y: 0 };
  if (m.state === "thinking") look = { x: 0.6 + Math.sin(t * 0.9) * 0.25, y: -0.85 };
  else if (m.state === "working") look = { x: Math.sin(t * 4.2) * 0.95, y: 0.3 };
  else if (!asleep && aim) look = aim;
  spring(m.eyes, 0, 2, look.x * EYES.x, 210, 24, dt);
  spring(m.eyes, 1, 2, look.y * EYES.y, 210, 24, dt);
  const follow = m.state === "working" ? 0.1 : BODY; // reading moves the eyes, not the whole body
  spring(m.body, 0, 2, look.x * EYES.x * follow, 70, 9, dt);
  spring(m.body, 1, 2, look.y * EYES.y * follow, 70, 9, dt);
  const curious = hover && !asleep;
  spring(m.tilt, 0, 1, (m.state === "needs" ? 8 : 0) + look.x * (curious ? 9 : 4), 90, 10, dt);
  spring(m.size, 0, 1, curious ? 1.05 : 1, 160, 14, dt);

  let x = m.body[0], y = m.body[1], rot = m.tilt[0], sx = m.size[0], sy = m.size[0];
  y += asleep ? Math.sin(t * TAU / 7) * 1.6 : Math.sin(t * TAU / 3.8) * 2.4;
  if (asleep) sy *= 1 + Math.sin(t * TAU / 7) * 0.015;
  if (m.state === "thinking") rot += Math.sin(t * TAU / 3.2) * 5;
  if (m.state === "working") y -= Math.abs(Math.sin(t * TAU / 1.1)) * 3;
  if (m.state === "needs") {
    const age = now - m.since;
    const u = age < HOP ? age / HOP : hopAt(m, age) / HOP;
    if (u < 1) {
      y -= Math.sin(u * Math.PI) * 13;
      const s = u < 0.15 ? -0.1 * (u / 0.15) : u > 0.85 ? -0.1 * ((1 - u) / 0.15) : 0.06;
      sy *= 1 + s; sx *= 1 - s;
    }
  }
  if (done >= 0) {
    y -= Math.abs(Math.sin(done * Math.PI * 3)) * 12 * (1 - done);
    const j = jelly(done) * 0.12; sy *= 1 - j; sx *= 1 + j;
  }
  if (error >= 0) x += Math.sin(error * TAU * 3) * 7 * (1 - error);
  const click = since(now, m.click, CLICK);
  if (click >= 0) { const j = jelly(click) * 0.24; sy *= 1 - j; sx *= 1 + j * 0.8; }

  let lid = 1;
  for (const at of m.blinks) { const u = since(now, at, BLINK); if (u >= 0) lid = Math.min(lid, 1 - Math.sin(u * Math.PI) * 0.92); }
  if (now > m.blinks.at(-1) + BLINK) nextBlink(m, now);
  return { x, y, rot, sx, sy, ex: m.eyes[0], ey: m.eyes[1], lid, face: done >= 0 ? "happy" : asleep ? "shut" : "eyes" };
}

// isCalm: only the slow breath is left (or the rest between two hops): a few frames a second look the same
export function isCalm(m, now) {
  if (m.state === "working" || m.state === "thinking") return false;
  if (m.state === "needs") {
    const age = now - m.since, at = hopAt(m, age);
    if (age < HOP + 300 || at < HOP + 300 || at > HOP_EVERY - 80) return false;
  }
  if (m.moment || now - m.click < CLICK) return false;
  if (m.blinks.some((at) => now > at - 60 && now < at + BLINK)) return false;
  return Math.abs(m.eyes[2]) + Math.abs(m.eyes[3]) + Math.abs(m.body[2]) + Math.abs(m.body[3]) + Math.abs(m.tilt[1]) < 1.5;
}

// pace: how long the next frame may wait, in ms: the breath needs few, reading and thinking half, the rest every one
export function pace(m, now) {
  if (isCalm(m, now)) return 60;
  const steady = (m.state === "working" || m.state === "thinking") && !m.moment && now - m.since > 600 && now - m.click >= CLICK;
  return steady ? 28 : 0;
}

// leadState: a lead as its project's card says (GET /api/projects: status, the member's doing), needs = what waits on the user
export function leadState(project, member, needs) {
  if (needs > 0) return "needs";
  if (member?.doing) return member.doing === "task" ? "working" : "thinking";
  return project?.status === "Paused" ? "paused" : "idle";
}
export const assistantState = (status) => (status?.working ? "thinking" : "idle");
