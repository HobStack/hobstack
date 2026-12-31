// bot-live.js: the avatars that live (bot-motion.js): the sidebar's tabs, a chat's head, the assistant. One loop moves them all;
// it stops as soon as none of them moves, and when the window is hidden. The tabs are drawn
// again every few seconds: the motion is kept by place and owner, so a new drawing goes on from where the old one was.
import { el, svg } from "./ui.js";
import { needSprite, eyeRoom, botColors, edged } from "./bot.js";
import { restOf } from "./bot-logic.js";
import { newMotion, setMotion, clickMotion, dizzyMotion, flyMotion, isMad, stepMotion, aimAt, pace, FACE, signOf, SIGN_BOX, keepIn } from "./bot-motion.js";

const KEEP_MS = 20000;
const still = window.matchMedia("(prefers-reduced-motion: reduce)");
const motions = new Map(); // "place id" -> {id, m, seen}
// SIGNS: beside the head at the top left (a tab's number may be on the right); [path, class] over a dark line around
const Z = (x, y, s, t) => `M${x} ${y}h${s}v${t}l${-(s - 1.5 * t)} ${s - 2 * t}h${s - 1.5 * t}v${t}h${-s}v${-t}l${s - 1.5 * t} ${-(s - 2 * t)}h${-(s - 1.5 * t)}z`;
const QUERY = "M2 -1.5a6.6 6.6 0 1 1 10.4 5.4c-2.6 1.8 -3.4 2.8 -3.4 5.6", BULB = "M11 -7a10 10 0 0 0 -5.5 18.4q1.5 1.2 1.5 3.1h8q0 -1.9 1.5 -3.1a10 10 0 0 0 -5.5 -18.4z";
const SIGNS = {
  bang: [["M6 -8L16 -10L15 13L10 14zM12.5 19a4.6 4.6 0 1 0 .1 0z", ""]],
  query: [[QUERY, "bot-line-back"], ["M9 16.5a3.6 3.6 0 1 0 .1 0z", ""], [QUERY, "bot-line"]],
  sleep: [[Z(2, 3, 16, 4), ""], [Z(-9, -11, 11, 3), ""]],
  bulb: [[BULB, ""], ["M7.5 17h7v2.6q0 2.4 -3.5 2.4t-3.5 -2.4z", "bot-cap"]],
};
const FLOAT_ROOM = 15;     // free around the desktop icon in its window (float.html: 11 of its 68 px), in the drawing's units
const states = new Map();  // id -> {state, last}
const marks = new Set();   // {key, node, move, look, lid, faces, signs, face, born}
const mouse = { x: 0, y: 0, at: -Infinity, fed: false }; // fed: told by feedCursor, not seen by the page
let over = false; // the cursor is on the place of one of them
let frame = 0, timer = 0, seeds = 0;

// liveMark: as botMark, alive. place = where it is drawn; id = whose it is ("a<agent id>", "kai"), which setBotState moves.
export function liveMark(bot, cls, { place, id, style = "" }) {
  needSprite();
  const now = performance.now(), key = `${place} ${id}`;
  let own = motions.get(key);
  if (!own) {
    own = { id, m: newMotion(++seeds, now, restOf(bot)), seen: now, shape: bot.shape };
    own.m.state = states.get(id)?.state || "idle"; // no "just started": it was already doing it
    motions.set(key, own);
  }
  // another avatar stands another way; in the avatar window only another shape does, or it would sway while a color is chosen
  if (place !== "picker" || own.shape !== bot.shape) { own.shape = bot.shape; own.m.rest = restOf(bot); }
  const use = (kind) => svg("g", { class: `bot-face bot-${kind}` }, svg("use", { href: `#${kind}-${bot.shape}` }));
  const faces = { eyes: use("eyes"), happy: use("happy"), shut: use("shut"), wow: use("wow"), hey: use("hey"), mad: use("mad"), dizzy: use("dizzy"), ask: use("ask"), hurt: use("hurt") };
  const lid = svg("g", { class: "bot-lid" }, faces.eyes);
  const look = svg("g", {}, lid, faces.happy, faces.shut, faces.wow, faces.hey, faces.mad, faces.dizzy, faces.ask, faces.hurt);
  const signs = Object.fromEntries(Object.entries(SIGNS).map(([kind, parts]) => [kind, svg("g", { class: `bot-sign bot-${kind} off` }, parts.map(([d, c]) => svg("path", { d, class: c || null })))]));
  const signAt = svg("g", {}, Object.values(signs)); // moved only on the desktop (paint)
  const move = svg("g", {}, svg("use", { href: `#bot-${bot.shape}` }), look, signAt);
  const node = edged(el("span", { class: `${cls} bot-mark bot-live`, style: `${botColors(bot)};${style}`, "aria-hidden": "true" }, svg("svg", { viewBox: "0 0 100 100" }, move)), bot.body);
  const mark = { key, node, move, look, lid, faces, signs, signAt, tight: place === "float", face: "", born: now };
  marks.add(mark);
  paint(mark, still.matches ? stillPose(own.m) : stepMotion(own.m, now, null, false));
  wake();
  return node;
}

// setBotState: what an agent or the assistant does now, in every place it is drawn; last = how its last run ended
export function setBotState(id, state, last = "") {
  if (states.get(id)?.state === state) return;
  states.set(id, { state, last });
  const now = performance.now();
  for (const own of motions.values()) if (own.id === id) setMotion(own.m, state, now, last);
  if (still.matches) drawStill(); else wake();
}

const stillPose = (m) => ({ x: 0, y: 0, rot: m.rest.tilt, sx: 1, sy: 1, ex: m.rest.x, ey: m.rest.y, ew: 1, eh: 1, lid: 1, face: FACE[m.state] || "eyes" });
function drawStill() { for (const k of marks) { const own = motions.get(k.key); if (own) paint(k, stillPose(own.m)); } }

const n = (v) => Math.round(v * 50) / 50; // finer than a screen shows
function paint(k, p) {
  const sign = signOf(motions.get(k.key)?.m.state, p.face);
  if (k.sign !== sign) {
    k.sign = sign;
    k.at = ""; // its place too
    for (const [kind, g] of Object.entries(k.signs)) g.classList.toggle("off", kind !== sign);
  }
  const now = `${n(p.x)} ${n(p.y)} ${n(p.rot)} ${n(p.sx)} ${n(p.sy)} ${n(p.ex)} ${n(p.ey)} ${n(p.ew)} ${n(p.eh)} ${n(p.lid)} ${p.face}`;
  if (k.at === now) return;
  k.at = now;
  // around the feet for the squash, around the middle for the tilt
  k.move.setAttribute("transform", `translate(${n(p.x)} ${n(p.y)}) rotate(${n(p.rot)} 50 62) translate(50 90) scale(${n(p.sx)} ${n(p.sy)}) translate(-50 -90)`);
  if (k.tight && sign) { // a sign that goes keeps its place while it fades
    const by = keepIn(SIGN_BOX[sign], p, FLOAT_ROOM);
    k.signAt.setAttribute("transform", `translate(${n(by.x)} ${n(by.y)})`);
  }
  const at = eyeRoom(motions.get(k.key)?.shape), cx = at?.cx ?? 50, cy = at?.cy ?? 50;
  k.look.setAttribute("transform", `translate(${n(p.ex + cx)} ${n(p.ey + cy)}) scale(${n(p.ew)} ${n(p.eh)}) translate(${n(-cx)} ${n(-cy)})`);
  const lid = p.lid < 1 ? `scaleY(${n(p.lid)})` : "";
  if (k.lid.style.transform !== lid) k.lid.style.transform = lid;
  if (k.face !== p.face) {
    k.face = p.face;
    for (const [name, g] of Object.entries(k.faces)) g.classList.toggle("off", name !== p.face); // app.css fades one into the other
    k.node.classList.toggle("bot-mad", p.face === "mad");
  }
}

const host = (node) => node.closest("a, button, summary") || node;
// pressedOn: the avatars whose place (a tab, a button) holds the target
const pressedOn = (target) => [...new Set([...marks].filter((k) => k.node.isConnected && host(k.node).contains(target)).map((k) => motions.get(k.key)).filter(Boolean))];
function tick() {
  frame = 0;
  const now = performance.now();
  const live = new Map(); // key -> its marks on screen
  for (const k of marks) {
    if (k.node.isConnected) { if (!live.has(k.key)) live.set(k.key, []); live.get(k.key).push(k); }
    else if (now - k.born > 3000) marks.delete(k); // a page being drawn has a moment to come on screen
  }
  for (const [key, own] of motions) {
    if (live.has(key)) own.seen = now;
    else if (now - own.seen > KEEP_MS) motions.delete(key);
  }
  if (!marks.size || document.hidden || still.matches) return; // liveMark, the window or the setting wakes it
  // every place is read before anything is written, so the page is laid out once
  const seen = [...live].map(([key, list]) => {
    const node = list.at(-1).node, r = node.getBoundingClientRect(), place = host(node);
    const hover = mouse.at > 0 && r.width > 0 && (mouse.fed || place.matches(":hover"));
    const own = motions.get(key);
    own.m.room = eyeRoom(own.shape)?.room;
    return { m: own.m, list, r, hover, reach: hover ? Math.min(120, Math.max(place.offsetWidth, place.offsetHeight, 48) / 2) : 0 };
  });
  let rest = Infinity;
  for (const { m, list, r, hover, reach } of seen) {
    if (!r.width) { m.at = now; continue; } // not shown
    const cx = r.left + r.width / 2, cy = r.top + r.height / 2;
    const touched = mouse.fed && Math.hypot(mouse.x - cx, mouse.y - cy) < r.width * 0.6; // the desktop icon: on it, not only near
    const pose = stepMotion(m, now, hover ? aimAt(cx, cy, mouse.x, mouse.y, reach) : null, hover, touched);
    for (const k of list) paint(k, pose);
    rest = Math.min(rest, pace(m, now));
  }
  if (rest === Infinity) return; // still: the cursor, a click or a new state wakes it
  if (rest) timer = setTimeout(() => { timer = 0; next(); }, rest - 8); else next(); // a frame is up to 16 ms away
}

// feedCursor: the cursor's place on a page that does not see it (float.js, one avatar alone); null = it left
export function feedCursor(at) {
  mouse.fed = !!at;
  if (at) { mouse.x = at.x; mouse.y = at.y; }
  mouse.at = at ? performance.now() : -Infinity;
  wake();
}

// spinned: it was dragged around in circles (float.js)
export function spinned(id) {
  if (still.matches) return;
  for (const own of motions.values()) if (own.id === id) dizzyMotion(own.m, performance.now());
  wake();
}

// thrown: it flies to the edge of the screen (float.js)
export function thrown(id, how) {
  if (still.matches) return;
  for (const own of motions.values()) if (own.id === id) flyMotion(own.m, performance.now(), how);
  wake();
}

const next = () => { frame ||= requestAnimationFrame(tick); };
function wake() {
  if (document.hidden || still.matches) return;
  if (timer) { clearTimeout(timer); timer = 0; }
  next();
}

document.addEventListener("pointermove", (e) => { mouse.x = e.clientX; mouse.y = e.clientY; mouse.at = performance.now();
  const was = over;
  over = [...marks].some((k) => k.node.isConnected && host(k.node).contains(e.target));
  if (over || was) wake();
}, { passive: true });
document.documentElement.addEventListener("pointerleave", () => { mouse.at = -Infinity; if (over) { over = false; wake(); } });
document.addEventListener("pointerdown", (e) => {
  const now = performance.now();
  for (const own of still.matches ? [] : pressedOn(e.target)) {
    if (!clickMotion(own.m, now)) continue;
    for (const o of motions.values()) if (o.id === own.id) o.m.mad = now; // it is mad wherever it is drawn
  }
  if (marks.size) wake();
}, { passive: true, capture: true });
// a mad one takes no clicks until it calms down (bot-motion.js MAD); the keyboard still works
document.addEventListener("click", (e) => {
  if (e.detail && pressedOn(e.target).some((own) => isMad(own.m, performance.now()))) { e.preventDefault(); e.stopImmediatePropagation(); }
}, true);
document.addEventListener("visibilitychange", wake);
still.addEventListener("change", () => { if (still.matches) drawStill(); else wake(); });
