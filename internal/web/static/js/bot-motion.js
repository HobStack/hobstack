// bot-motion.js: how a live avatar moves (bot-live.js draws it). Pure: a motion is a plain object, stepMotion moves it to a
// moment and gives the pose. Units: the shape is 100 wide. No DOM; tested in scripts/jstest/bot-motion.test.mjs.
//
// It stands still, the head leaning a little (LEAN), unless something happens. States: idle, thinking (looks up and aside, sways), working (reads left and right, bobs),
// news (it said something the user has not read: one hop, then the head to the other side, with a big smile),
// needs (one hop, then the head stays tilted, with a surprised face), paused (eyes shut). Under the cursor (hover) any of them looks at it and blinks.
// Moments over them: done (happy eyes), error (a shake), click.

const EYES = { x: 7, y: 6 }; // how far the eyes go
const BODY = 0.3;            // the body goes this much of it
export const LEAN = 6;       // degrees, at rest; the still drawings lean as much (app.css .bot-mark)
const HOP = 620, DONE = 1800, ERROR = 520, CLICK = 700, BLINK = 150;
const TAU = Math.PI * 2;

// newMotion: seed = any number, so two bots never move together
export function newMotion(seed, now) {
  const m = { seed, state: "idle", since: now, moment: null, click: -Infinity, at: now, random: (Math.imul(seed + 1, 2654435761) >>> 0) || 1,
    eyes: [0, 0, 0, 0], body: [0, 0, 0, 0], tilt: [LEAN, 0], size: [1, 0], blinks: [], hover: false };
  m.phase = random(m) * TAU;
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

// aimAt: where the cursor is from the bot, -1..1 on each axis; closer than reach the eyes move less
export function aimAt(cx, cy, x, y, reach = 120) {
  const dx = x - cx, dy = y - cy, d = Math.hypot(dx, dy);
  if (!d) return { x: 0, y: 0 };
  const k = Math.min(1, d / reach) / d;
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

const since = (now, at, len) => { const u = (now - at) / len; return u >= 0 && u < 1 ? u : -1; };
// hops: a state that starts with a hop; after its work it is the happy jump of "done" instead
const hops = (m) => m.state === "needs" || (m.state === "news" && m.moment?.kind !== "done");
// jelly: a squash that springs back, 0..1 in, around 0 out
const jelly = (u) => Math.exp(-5 * u) * Math.cos(u * TAU * 2.2) * (1 - u);

// stepMotion: aim = where the cursor is while it is over the bot's place (hover), else null. -> {x, y, rot, sx, sy: the body; ex, ey, lid (1 = open): the eyes; face: eyes | happy | shut | wow | hey}
export function stepMotion(m, now, aim, hover) {
  const dt = Math.min(0.05, Math.max(0, (now - m.at) / 1000));
  m.at = now;
  const t = now / 1000 + m.phase, asleep = m.state === "paused" && !hover;
  if (hover && !m.hover) nextBlink(m, now);
  if (!hover && m.hover) m.blinks = m.blinks.filter((at) => at <= now);
  m.hover = hover;
  if (m.moment && since(now, m.moment.at, m.moment.kind === "done" ? DONE : ERROR) < 0) m.moment = null;
  const done = m.moment?.kind === "done" ? since(now, m.moment.at, DONE) : -1;
  const error = m.moment?.kind === "error" ? since(now, m.moment.at, ERROR) : -1;

  // where it looks
  let look = { x: 0, y: 0 };
  if (hover && aim) look = aim;
  else if (m.state === "thinking") look = { x: 0.6 + Math.sin(t * 0.9) * 0.25, y: -0.85 };
  else if (m.state === "working") look = { x: Math.sin(t * 4.2) * 0.95, y: 0.3 };
  spring(m.eyes, 0, 2, look.x * EYES.x, 210, 24, dt);
  spring(m.eyes, 1, 2, look.y * EYES.y, 210, 24, dt);
  const follow = m.state === "working" && !hover ? 0.1 : BODY; // reading moves the eyes, not the whole body
  spring(m.body, 0, 2, look.x * EYES.x * follow, 70, 9, dt);
  spring(m.body, 1, 2, look.y * EYES.y * follow, 70, 9, dt);
  spring(m.tilt, 0, 1, (m.state === "needs" ? 12 : hover || m.state === "working" || m.state === "thinking" ? 0 : m.state === "news" ? -LEAN - 2 : LEAN) + look.x * (hover ? 9 : 4), 90, 10, dt);
  spring(m.size, 0, 1, hover ? 1.05 : 1, 160, 14, dt);

  let x = m.body[0], y = m.body[1], rot = m.tilt[0], sx = m.size[0], sy = m.size[0];
  if (m.state === "thinking") rot += Math.sin(t * TAU / 3.2) * 5;
  if (m.state === "working") y -= Math.abs(Math.sin(t * TAU / 1.1)) * 3;
  if (hops(m)) {
    const u = since(now, m.since, HOP);
    if (u >= 0) {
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
  if (m.blinks.length && now > m.blinks.at(-1) + BLINK) { if (hover) nextBlink(m, now); else m.blinks = []; }
  return { x, y, rot, sx, sy, ex: m.eyes[0], ey: m.eyes[1], lid, face: done >= 0 ? "happy" : m.state === "needs" ? "wow" : m.state === "news" ? "hey" : asleep ? "shut" : "eyes" };
}

// pace: how long the next frame may wait, in ms; Infinity = nothing moves until something happens
export function pace(m, now) {
  if (m.moment || now - m.click < CLICK || (hops(m) && now - m.since < HOP + 100)) return 0;
  if ((m.state === "working" || m.state === "thinking") && !m.hover) return now - m.since > 600 ? 28 : 0;
  const speed = [m.eyes[2], m.eyes[3], m.body[2], m.body[3], m.tilt[1], m.size[1] * 20].reduce((a, v) => a + Math.abs(v), 0);
  if (speed > 0.1 || m.blinks.some((at) => now > at - 60 && now <= at + BLINK)) return 0;
  return m.hover ? 40 : Infinity;
}

// leadState: an agent as its project's card says (GET /api/projects: status, each member's doing); needs = what waits on the
// user. Work shows first; a root lead works also while anyone of its project's team does: the task is with them, the work is its own.
export function leadState(project, member, needs) {
  if (member?.doing) return member.doing === "task" ? "working" : "thinking";
  if (member?.isRoot && project?.team?.some((a) => a.doing)) return "working";
  if (needs > 0) return "needs";
  return project?.status === "Paused" ? "paused" : "idle";
}
export const assistantState = (status) => (status?.working ? "thinking" : status?.unread ? "news" : "idle");
