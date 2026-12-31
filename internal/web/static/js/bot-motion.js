// bot-motion.js: how a live avatar moves (bot-live.js draws it). Pure: a motion is a plain object, stepMotion moves it to a
// moment and gives the pose. Units: the shape is 100 wide. No DOM; tested in scripts/jstest/bot-motion.test.mjs.
//
// It stands still, the head leaning and the eyes aside, each its own way (rest, bot-logic.js restOf), unless something happens. States: idle, thinking (looks up, from side to side, and sways), working (reads left and right, the whole body with it, and bounces),
// news (it said something the user has not read: one hop, then the head to the other side, with a big smile),
// idea (as news: the assistant has a suggestion), needs (one hop, then the head stays tilted, with a surprised face), asks (the same, one brow up:
// a question), hurt (its last run failed: sad, with a plaster), paused (eyes shut). Some have a sign at the top left (SIGN). Under the cursor (hover) any of them straightens its head,
// the body goes and turns after it and its eyes slide further, as far as the shape lets them (m.room, bot-logic.js roomOf), narrower near the edge as on a ball; it blinks.
// Moments over them: done (happy eyes), error (a shake), click; mad (clicked too many times: it shakes its head at more clicks),
// dizzy (dragged around in circles), fly (the desktop icon thrown: it rolls over once and squashes on the edge), touched (the desktop icon under the cursor itself: a hop and happy eyes).

const FACE_ROOM = 8;         // how far a drawn face goes (it is wider than the eyes), and the eyes until their shape's room is known
const BODY = { x: 5.5, y: 4.5 }; // how far the body goes after the eyes, a moment later and softer
const TURN = 5, NARROW = 0.05;   // and it turns that way: degrees, and how much narrower it gets, as a solid thing would
export const LEAN = 6;       // degrees, at rest, when it has no rest of its own
const HOP = 620, DONE = 1800, ERROR = 520, CLICK = 700, BLINK = 150;
const DIZZY = 3800, REFUSE = 420, LAND = 800;
export const MAD = 5000;                      // ms it stays mad
const MAD_CLICKS = 5, MAD_WITHIN = 2500;      // this many clicks in this time
const BLEND = 380;                            // from one movement into the next
const TAU = Math.PI * 2;

// FACE: a state's own face; SIGN: its sign, only with that face, so never while it is mad, dizzy or just done
export const FACE = { needs: "wow", asks: "ask", news: "hey", idea: "hey", hurt: "hurt", paused: "shut" };
const SIGN = { needs: "bang", asks: "query", idea: "bulb", paused: "sleep" };
export const signOf = (state, face) => (FACE[state] === face && SIGN[state]) || "";
// SIGN_BOX: how far each drawn sign goes, its line included (bot-live.js SIGNS): left, top, right, bottom of the 100 x 100 drawing
export const SIGN_BOX = { bang: [3.5, -12.5, 19.7, 30.7], query: [-3, -13.1, 20.2, 26.2], sleep: [-11.5, -13.5, 20.5, 21.5], bulb: [-1.5, -9.5, 23.5, 24.5] };
// keepIn: how much to move a sign, in the head's own drawing, so that the pose p (bot-live.js paint) leaves it whole in a window
// with only `room` around the avatar: the desktop icon's, which cuts what goes past its edge
export function keepIn([l, t, r, b], p, room) {
  const a = (p.rot * Math.PI) / 180, cos = Math.cos(a), sin = Math.sin(a);
  const at = [[l, t], [r, t], [l, b], [r, b]].map(([x, y]) => {
    const dx = p.sx * (x - 50), dy = 28 + p.sy * (y - 90);
    return [p.x + 50 + dx * cos - dy * sin, p.y + 62 + dx * sin + dy * cos];
  });
  const x = Math.max(0, -room - Math.min(...at.map((c) => c[0]))), y = Math.max(0, -room - Math.min(...at.map((c) => c[1])));
  return x || y ? { x: (x * cos + y * sin) / p.sx, y: (y * cos - x * sin) / p.sy } : { x: 0, y: 0 };
}

// newMotion: seed = any number, so two bots never move together
export function newMotion(seed, now, rest = { tilt: LEAN, x: 0, y: 0 }) {
  const m = { seed, rest, state: "idle", since: now, moment: null, click: -Infinity, at: now, random: (Math.imul(seed + 1, 2654435761) >>> 0) || 1,
    eyes: [rest.x, rest.y, 0, 0], body: [0, 0, 0, 0], tilt: [rest.tilt, 0], room: null, blinks: [], hover: false, awake: false,
    clicks: [], mad: -Infinity, refuse: -Infinity, dizzy: -Infinity, fly: null, touched: false, greet: -Infinity,
    doing: "", last: null, from: null, blend: -Infinity };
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
    else if (last === "done" && !waits(state)) m.moment = { kind: "done", at: now };
  }
}

// isMad: it does not take clicks now
export const isMad = (m, now) => now - m.mad < MAD;

// clickMotion: true = this click was one too many
export function clickMotion(m, now) {
  if (isMad(m, now)) { m.refuse = now; return false; }
  m.clicks = [...m.clicks.filter((at) => now - at < MAD_WITHIN), now];
  if (m.clicks.length >= MAD_CLICKS) { m.clicks = []; m.mad = m.refuse = now; return true; }
  m.click = now;
  m.blinks = [now + 40];
  return false;
}

export function dizzyMotion(m, now) { m.dizzy = now; }
// flyMotion: dir = 1 to the right, -1 to the left; ms until it hits the edge; wall = a side one, not the top or the bottom
export function flyMotion(m, now, { dir, ms, wall }) { m.fly = { at: now, dir, ms, wall }; }

// spinBy: the way it is dragged. s = {} at the start of a drag; true once it went around, nearly a whole turn, within 4 s: the turns of its
// path add up, one way minus the other. A sharp turn back is no part of a
// circle: SHAKES of them within 1.5 s, each after at least 40 px, are a shake, and that makes it dizzy too.
const SHAKES = 5;
export function spinBy(s, x, y, now) {
  if (s.x === undefined) { Object.assign(s, { x, y, turns: [], backs: [], went: 0 }); return false; }
  const dx = x - s.x, dy = y - s.y;
  if (Math.hypot(dx, dy) < 6) return false;
  const way = Math.atan2(dy, dx);
  let shaken = false;
  if (s.way !== undefined) {
    const turn = Math.atan2(Math.sin(way - s.way), Math.cos(way - s.way));
    if (Math.abs(turn) < 2.4) s.turns.push([now, turn]);
    else {
      if (s.went >= 40) s.backs = [...s.backs.filter((at) => now - at < 1500), now];
      s.went = 0;
      shaken = s.backs.length >= SHAKES;
      if (shaken) s.backs = s.backs.slice(2); // two more keep it dizzy
    }
  }
  s.turns = s.turns.filter(([at]) => now - at < 4000);
  s.went += Math.hypot(dx, dy);
  Object.assign(s, { x, y, way });
  if (shaken) return true;
  if (Math.abs(s.turns.reduce((a, [, t]) => a + t, 0)) < TAU * 0.85) return false;
  s.turns = s.turns.slice(Math.floor(s.turns.length / 2)); // one more turn keeps it dizzy
  return true;
}

// aimAt: where the cursor is from the bot, -1..1 on each axis; closer than reach the eyes move less
export function aimAt(cx, cy, x, y, reach = 120) {
  const dx = x - cx, dy = y - cy, d = Math.hypot(dx, dy);
  if (!d) return { x: 0, y: 0 };
  const k = Math.min(1, d / reach) ** 0.7 / d; // near its middle too the eyes already go
  return { x: dx * k, y: dy * k };
}

// roomAt: how far the eyes may go toward x, y; room = the distances around, from the right clockwise (bot-logic.js roomOf)
export function roomAt(room, x, y) {
  if (!room?.length || (!x && !y)) return FACE_ROOM;
  const at = ((Math.atan2(y, x) / TAU + 1) % 1) * room.length, i = Math.floor(at), k = at - i;
  return room[i % room.length] * (1 - k) + room[(i + 1) % room.length] * k;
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
const waits = (state) => state === "needs" || state === "asks", tells = (state) => state === "news" || state === "idea";
const hops = (m) => waits(m.state) || (tells(m.state) && m.moment?.kind !== "done");
// jelly: a squash that springs back, 0..1 in, around 0 out; it goes in over the first moment
const IN = 0.09;
const jelly = (u) => (u < IN ? Math.sin((u / IN) * Math.PI / 2) : spring1((u - IN) / (1 - IN)));
const spring1 = (u) => Math.exp(-5 * u) * Math.cos(u * TAU * 2.2) * (1 - u);

// stepMotion: aim = where the cursor is while it is over the bot's place (hover), else null. -> {x, y, rot, sx, sy: the body; ex, ey, ew, eh (their size), lid (1 = open): the eyes; face: eyes | happy | shut | wow | ask | hey | hurt | mad | dizzy}
// touched: the cursor is on the bot itself (only the desktop icon says it)
export function stepMotion(m, now, aim, hover, touched = false) {
  const pose = poseAt(m, now, aim, hover, touched);
  // nothing jumps: when what it does changes, the new movement starts from where the old one left it, and the difference melts away
  const doing = [m.state, m.moment?.kind, m.click, m.refuse, isMad(m, now), since(now, m.dizzy, DIZZY) >= 0, m.greet, m.fly?.at].join();
  if (m.last && doing !== m.doing) { m.blend = now; m.from = SMOOTH.map((k) => m.last[k] - pose[k]); m.from[2] -= Math.round(m.from[2] / 360) * 360; }
  m.doing = doing;
  const u = since(now, m.blend, BLEND);
  if (u >= 0) { const left = (1 - u) ** 2 * (1 + 2 * u); SMOOTH.forEach((k, i) => { pose[k] += m.from[i] * left; }); }
  m.last = pose;
  return pose;
}
const SMOOTH = ["x", "y", "rot", "sx", "sy", "ex", "ey"];

function poseAt(m, now, aim, hover, touched) {
  const dt = Math.min(0.05, Math.max(0, (now - m.at) / 1000));
  m.at = now;
  const t = now / 1000 + m.phase, asleep = m.state === "paused" && !hover;
  const awake = hover || m.state === "working" || m.state === "thinking"; // then it blinks now and then
  if (awake && !m.awake) nextBlink(m, now);
  if (!awake && m.awake) m.blinks = m.blinks.filter((at) => at <= now);
  m.awake = awake;
  m.hover = hover;
  if (touched && !m.touched) m.greet = now;
  m.touched = touched;
  const mad = isMad(m, now), dizzy = since(now, m.dizzy, DIZZY);
  if (m.moment && since(now, m.moment.at, m.moment.kind === "done" ? DONE : ERROR) < 0) m.moment = null;
  const done = m.moment?.kind === "done" ? since(now, m.moment.at, DONE) : -1;
  const error = m.moment?.kind === "error" ? since(now, m.moment.at, ERROR) : -1;

  // where it looks
  let look = { x: 0, y: 0 };
  if (hover && aim) look = aim;
  else if (m.state === "thinking") look = { x: Math.sin(t * 1.2) * 0.85, y: -0.6 + Math.cos(t * 2.4) * 0.2 };
  else if (m.state === "working") look = { x: Math.sin(t * 2.8) * 0.92, y: 0.3 + Math.sin(t * 1.4) * 0.2 };
  const { rest } = m, resting = !hover && !m.moment && (m.state === "idle" || m.state === "paused" || m.state === "hurt"), side = Math.sign(rest.tilt) || 1;
  const drawn = touched || m.moment?.kind === "done" || (FACE[m.state] && m.state !== "paused"), far = roomAt(m.room, look.x, look.y);
  const go = drawn ? Math.min(far, FACE_ROOM) : far;
  // no spring back at the end: they arrive softly and stay
  spring(m.eyes, 0, 2, resting ? rest.x : look.x * go, 270, 32, dt);
  spring(m.eyes, 1, 2, resting ? rest.y : look.y * go, 270, 32, dt);
  // the body comes after them, softer: it swings a little past and back
  spring(m.body, 0, 2, look.x * BODY.x, 95, 14, dt);
  spring(m.body, 1, 2, look.y * BODY.y, 95, 14, dt);
  spring(m.tilt, 0, 1, (waits(m.state) ? 12 : hover || m.state === "working" || m.state === "thinking" ? 0 : tells(m.state) ? -rest.tilt - side * 2 : rest.tilt) + look.x * TURN, 110, 16, dt);

  let x = m.body[0], y = m.body[1], rot = m.tilt[0], sx = 1, sy = 1;
  const stretch = (by) => { sy *= 1 + by; sx *= 1 - by; };
  stretch(Math.abs(x / BODY.x) * NARROW - Math.max(0, y / BODY.y) * NARROW); // turned aside it is narrower, looking down it sits lower
  if (m.state === "thinking") { rot += Math.sin(t * TAU / 3) * 6; y -= (1 - Math.cos(t * TAU / 1.5)) * 1.5; stretch(Math.sin(t * TAU / 1.5) * 0.025); }
  if (m.state === "working") { // a soft bounce: lower and wider at the bottom, taller at the top
    const up = (1 - Math.cos(t * TAU / 0.95)) / 2;
    y -= up * 6; stretch((up - 0.5) * 0.09);
  }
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

  const greet = since(now, m.greet, HOP);
  if (greet >= 0 && !mad && dizzy < 0) {
    y -= Math.abs(Math.sin(greet * Math.PI * 2)) * 9 * (1 - greet);
    const j = jelly(greet) * 0.1; sy *= 1 - j; sx *= 1 + j;
  }
  const refuse = since(now, m.refuse, REFUSE);
  if (refuse >= 0) { x += Math.sin(refuse * TAU * 2.5) * 6 * (1 - refuse); rot += Math.sin(refuse * TAU * 2.5) * 5 * (1 - refuse); }
  const { fly } = m, air = fly ? since(now, fly.at, fly.ms) : -1, land = fly ? since(now, fly.at + fly.ms, LAND) : -1;
  if (air >= 0) { // one roll the way it goes, all of it done as it hits the edge
    rot += fly.dir * 360 * air;
    const j = 0.1 * Math.sin(air * Math.PI); sx *= 1 - j; sy *= 1 - j;
  } else if (land >= 0) {
    const j = jelly(land) * 0.24, a = 1 - j, b = 1 + j * 0.7;
    sx *= fly.wall ? a : b; sy *= fly.wall ? b : a;
  } else m.fly = null;
  let ex = m.eyes[0], ey = m.eyes[1];
  if (dizzy >= 0) { // it goes round by itself, less and less
    const k = Math.min(1, (1 - dizzy) * 1.6), a = (now / 1000) * TAU * 1.15;
    x += Math.cos(a) * 6 * k; y += Math.sin(a) * 2.5 * k; rot += Math.sin(a) * 17 * k;
    ex = Math.cos(a * 1.4) * 4 * k; ey = Math.sin(a * 1.4) * 3 * k;
  }

  // on a ball: near the edge they are narrower and closer together
  const thin = (v) => 1 - 0.22 * Math.min(1, Math.abs(v) / 18) ** 2, ew = thin(ex), eh = thin(ey * 0.8);

  let lid = 1;
  for (const at of m.blinks) { const u = since(now, at, BLINK); if (u >= 0) lid = Math.min(lid, 1 - Math.sin(u * Math.PI) * 0.92); }
  if (m.blinks.length && now > m.blinks.at(-1) + BLINK) { if (awake) nextBlink(m, now); else m.blinks = []; }
  return { x, y, rot, sx, sy, ex, ey, ew, eh, lid, face: mad ? "mad" : dizzy >= 0 ? "dizzy" : done >= 0 || air >= 0 || land >= 0 ? "happy" : m.state !== "paused" && FACE[m.state] ? FACE[m.state] : touched ? "happy" : asleep ? "shut" : "eyes" };
}

// pace: how long the next frame may wait, in ms; Infinity = nothing moves until something happens
export function pace(m, now) {
  if (now - m.blend < BLEND + 50 || now - m.dizzy < DIZZY + 50 || now - m.refuse < REFUSE + 50 || now - m.greet < HOP) return 0;
  const calm = m.mad + MAD - now; // its face changes back then
  return calm > 0 ? Math.min(calm + 10, paceOf(m, now)) : paceOf(m, now);
}
function paceOf(m, now) {
  if (m.moment || m.fly || now - m.click < CLICK || (hops(m) && now - m.since < HOP + 100)) return 0;
  if (m.state === "working" || m.state === "thinking") return 0; // every frame of the screen, or it looks jerky
  const speed = [m.eyes[2], m.eyes[3], m.body[2], m.body[3], m.tilt[1]].reduce((a, v) => a + Math.abs(v), 0);
  if (speed > 0.1 || m.blinks.some((at) => now > at - 60 && now <= at + BLINK)) return 0;
  return m.hover ? 40 : Infinity;
}

// leadState: an agent as its project's card says (GET /api/projects: status, each member's doing); needs = what waits on the
// user. Work shows first; a root lead works also while anyone of its project's team does: the task is with them, the work is its own.
// One sign at a time, the most urgent: what needs the user, a failed run, a message not read, a stopped team.
export function leadState(project, member, needs) {
  if (member?.doing) return member.doing === "task" ? "working" : "thinking";
  if (member?.isRoot && project?.team?.some((a) => a.doing)) return "working";
  const wait = waitKind(project, needs);
  if (wait) return wait === "limit" ? "paused" : wait;
  if (member?.lastRun === "failed") return "hurt";
  if (member?.unread) return "news";
  return project?.status === "Paused" ? "paused" : "idle";
}
// waitKind: "asks" = only questions wait, "limit" = only the account's usage limit, which ends by itself; "needs" = anything else; "" = nothing
export function waitKind(project, needs) {
  if (!(needs > 0)) return "";
  if (needs === project?.openQuestions) return "asks";
  return needs === 1 && project?.usage?.waiting ? "limit" : "needs";
}
// assistantState: of what the user has not read, a question of its own comes first, then a suggestion
export function assistantState(status) {
  if (status?.working) return "thinking";
  if (status?.error) return "hurt";
  if (!status?.unread) return "idle";
  return status.nudge?.question ? "asks" : status.nudge?.idea ? "idea" : "news";
}
