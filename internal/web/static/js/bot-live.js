// bot-live.js: the avatars that live (bot-motion.js): the sidebar's tabs, a chat's head, the assistant. One loop moves them all;
// it slows down when only their breath is left and stops when none is on screen or the window is hidden. The tabs are drawn
// again every few seconds: the motion is kept by place and owner, so a new drawing goes on from where the old one was.
import { el, svg } from "./ui.js";
import { needSprite, botColors } from "./bot.js";
import { faint, rgbOf } from "./bot-logic.js";
import { newMotion, setMotion, clickMotion, stepMotion, aimAt, pace } from "./bot-motion.js";

const GAZE_MS = 6000, KEEP_MS = 20000;
const still = window.matchMedia("(prefers-reduced-motion: reduce)");
const motions = new Map(); // "place id" -> {id, m, seen}
const states = new Map();  // id -> {state, last}
const marks = new Set();   // {key, node, move, look, lid, faces, face, born}
const mouse = { x: 0, y: 0, at: -Infinity };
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
  const faces = { eyes: use("eyes"), happy: use("happy"), shut: use("shut") };
  const lid = svg("g", { class: "bot-lid" }, faces.eyes);
  const look = svg("g", {}, lid, faces.happy, faces.shut);
  const move = svg("g", {}, svg("use", { href: `#bot-${bot.shape}` }), look);
  // no tile behind it: a body as dark (or as light) as the page gets a line around
  const page = (getComputedStyle(document.body).backgroundColor.match(/[\d.]+/g) || []).slice(0, 3).map(Number);
  const edge = page.length === 3 && faint(rgbOf(bot.body), page) ? " bot-edge" : "";
  const node = el("span", { class: `${cls} bot-mark bot-live${edge}`, style: `${botColors(bot)};${style}`, "aria-hidden": "true" }, svg("svg", { viewBox: "0 0 100 100" }, move));
  const mark = { key, node, move, look, lid, faces, face: "", born: now };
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

const stillPose = (m) => ({ x: 0, y: 0, rot: 0, sx: 1, sy: 1, ex: 0, ey: 0, lid: 1, face: m.state === "paused" ? "shut" : "eyes" });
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
  }
}

const host = (node) => node.closest("a, button, summary") || node;
// watches: does this one follow the cursor? In the sidebar only the open conversation, and not the assistant's floating
// button: one pair of eyes on the user, the others live their own life
const watches = (node) => !node.closest(".ptab:not(.active), .hs-assistant-button");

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
  const gaze = now - mouse.at < GAZE_MS;
  // every place is read before anything is written, so the page is laid out once
  const seen = [...live].map(([key, list]) => {
    const node = list.at(-1).node, r = node.getBoundingClientRect();
    return { m: motions.get(key).m, list, r, follow: watches(node), over: gaze && r.width > 0 && host(node).matches(":hover") };
  });
  let rest = now - mouse.at > 700 ? 60 : 0;
  for (const { m, list, r, over, follow } of seen) {
    if (!r.width) { m.at = now; continue; } // not shown
    const pose = stepMotion(m, now, gaze && follow ? aimAt(r.left + r.width / 2, r.top + r.height / 2, mouse.x, mouse.y) : null, over);
    for (const k of list) paint(k, pose);
    rest = Math.min(rest, pace(m, now));
  }
  if (rest) timer = setTimeout(() => { timer = 0; next(); }, rest - 8); else next(); // a frame is up to 16 ms away
}

const next = () => { frame ||= requestAnimationFrame(tick); };
function wake() {
  if (document.hidden || still.matches) return;
  if (timer) { clearTimeout(timer); timer = 0; }
  next();
}

document.addEventListener("pointermove", (e) => { mouse.x = e.clientX; mouse.y = e.clientY; mouse.at = performance.now(); if (marks.size) wake(); }, { passive: true });
document.documentElement.addEventListener("pointerleave", () => { mouse.at = -Infinity; });
document.addEventListener("pointerdown", (e) => {
  for (const k of marks) if (k.node.isConnected && host(k.node).contains(e.target)) { const own = motions.get(k.key); if (own) clickMotion(own.m, performance.now()); }
  if (marks.size) wake();
}, { passive: true, capture: true });
document.addEventListener("visibilitychange", wake);
still.addEventListener("change", () => { if (still.matches) drawStill(); else wake(); });
