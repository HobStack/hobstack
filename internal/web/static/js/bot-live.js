// bot-live.js: the avatars that live (bot-motion.js): the sidebar's tabs, a chat's head, the assistant. One loop moves them all;
// it stops as soon as none of them moves, and when the window is hidden. The tabs are drawn
// again every few seconds: the motion is kept by place and owner, so a new drawing goes on from where the old one was.
import { el, svg } from "./ui.js";
import { needSprite, botColors } from "./bot.js";
import { faint, rgbOf } from "./bot-logic.js";
import { LEAN, newMotion, setMotion, clickMotion, stepMotion, aimAt, pace } from "./bot-motion.js";

const KEEP_MS = 20000;
const still = window.matchMedia("(prefers-reduced-motion: reduce)");
const motions = new Map(); // "place id" -> {id, m, seen}
const states = new Map();  // id -> {state, last}
const marks = new Set();   // {key, node, move, look, lid, faces, bang, face, born}
const mouse = { x: 0, y: 0, at: -Infinity, fed: false }; // fed: told by feedCursor, not seen by the page
let over = false; // the cursor is on the place of one of them
let frame = 0, timer = 0, seeds = 0;

// liveMark: as botMark, alive. place = where it is drawn; id = whose it is ("a<agent id>", "kai"), which setBotState moves.
export function liveMark(bot, cls, { place, id, style = "" }) {
  needSprite();
  const now = performance.now(), key = `${place} ${id}`;
  let own = motions.get(key);
  if (!own) {
    own = { id, m: newMotion(++seeds, now), seen: now };
    own.m.state = states.get(id)?.state || "idle"; // no "just started": it was already doing it
    motions.set(key, own);
  }
  const use = (kind) => svg("g", { class: `bot-${kind}` }, svg("use", { href: `#${kind}-${bot.shape}` }));
  const faces = { eyes: use("eyes"), happy: use("happy"), shut: use("shut"), wow: use("wow"), hey: use("hey") };
  const lid = svg("g", { class: "bot-lid" }, faces.eyes);
  const look = svg("g", {}, lid, faces.happy, faces.shut, faces.wow, faces.hey);
  // with the surprised face: something waits on the user (top left: a tab's number may be on the right)
  const bang = svg("path", { class: "bot-bang", d: "M6 -8L16 -10L15 13L10 14zM12.5 19a4.6 4.6 0 1 0 .1 0z" });
  const move = svg("g", {}, svg("use", { href: `#bot-${bot.shape}` }), look, bang);
  // no tile behind it: a body as dark (or as light) as the page gets a line around
  const page = (getComputedStyle(document.body).backgroundColor.match(/[\d.]+/g) || []).slice(0, 3).map(Number);
  const edge = page.length === 3 && faint(rgbOf(bot.body), page) ? " bot-edge" : "";
  const node = el("span", { class: `${cls} bot-mark bot-live${edge}`, style: `${botColors(bot)};${style}`, "aria-hidden": "true" }, svg("svg", { viewBox: "0 0 100 100" }, move));
  const mark = { key, node, move, look, lid, faces, bang, face: "", born: now };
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

const stillPose = (m) => ({ x: 0, y: 0, rot: LEAN, sx: 1, sy: 1, ex: 0, ey: 0, lid: 1, face: m.state === "paused" ? "shut" : m.state === "needs" ? "wow" : m.state === "news" ? "hey" : "eyes" });
function drawStill() { for (const k of marks) { const own = motions.get(k.key); if (own) paint(k, stillPose(own.m)); } }

const n = (v) => Math.round(v * 50) / 50; // finer than a screen shows
function paint(k, p) {
  const at = `${n(p.x)} ${n(p.y)} ${n(p.rot)} ${n(p.sx)} ${n(p.sy)} ${n(p.ex)} ${n(p.ey)} ${n(p.lid)} ${p.face}`;
  if (k.at === at) return;
  k.at = at;
  // around the feet for the squash, around the middle for the tilt
  k.move.setAttribute("transform", `translate(${n(p.x)} ${n(p.y)}) rotate(${n(p.rot)} 50 62) translate(50 90) scale(${n(p.sx)} ${n(p.sy)}) translate(-50 -90)`);
  k.look.setAttribute("transform", `translate(${n(p.ex)} ${n(p.ey)})`);
  const lid = p.lid < 1 ? `scaleY(${n(p.lid)})` : "";
  if (k.lid.style.transform !== lid) k.lid.style.transform = lid;
  if (k.face !== p.face) {
    k.face = p.face;
    for (const [name, g] of Object.entries(k.faces)) g.style.display = name === p.face ? "" : "none";
    k.bang.style.display = p.face === "wow" ? "" : "none";
  }
}

const host = (node) => node.closest("a, button, summary") || node;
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
    return { m: motions.get(key).m, list, r, hover, reach: hover ? Math.min(120, Math.max(place.offsetWidth, place.offsetHeight, 48) / 2) : 0 };
  });
  let rest = Infinity;
  for (const { m, list, r, hover, reach } of seen) {
    if (!r.width) { m.at = now; continue; } // not shown
    const pose = stepMotion(m, now, hover ? aimAt(r.left + r.width / 2, r.top + r.height / 2, mouse.x, mouse.y, reach) : null, hover);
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
  for (const k of marks) if (k.node.isConnected && host(k.node).contains(e.target)) { const own = motions.get(k.key); if (own) clickMotion(own.m, performance.now()); }
  if (marks.size) wake();
}, { passive: true, capture: true });
document.addEventListener("visibilitychange", wake);
still.addEventListener("change", () => { if (still.matches) drawStill(); else wake(); });
