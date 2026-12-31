// bot.js: draws an avatar of bot-logic.js. The shapes are one sprite put in the page once, so a redraw never loads anything;
// a mark drawn before the sprite arrives fills in by itself.
import { wowPath, heyPath, madPath, dizzyPath, askPath, hurtPath, plasterAt, PLASTER, restOf, roomOf, faint, rgbOf } from "./bot-logic.js";
import { el, svg } from "./ui.js";

let sprite = null;
export function needSprite() {
  sprite ||= fetch("/agent-shapes.svg").then((r) => { if (!r.ok) throw new Error(r.status); return r.text(); }).then((text) => {
    const node = document.importNode(new DOMParser().parseFromString(text, "image/svg+xml").documentElement, true);
    document.body.append(hide(node));
  }).catch(() => { sprite = null; }); // the next mark asks again
  loadShapes();
}
function hide(node) {
  node.setAttribute("style", "position:absolute;width:0;height:0;overflow:hidden");
  node.setAttribute("aria-hidden", "true");
  return node;
}

// ---- the user's own shapes (GET /api/avatar-shapes): the same symbols, made here from their checked parts ----
let own = [], loading = null, ownSprite = null, canDraw = false;
const watchers = new Set();
export const ownShapes = () => own;
export const claudeDraws = () => canDraw;
export function onShapes(fn) { watchers.add(fn); return () => watchers.delete(fn); }

// loadShapes: once, or again when they changed (the app stream's "avatar_shapes")
export function loadShapes(again = false) {
  if (again) loading = null;
  loading ||= fetch("/api/avatar-shapes").then((r) => { if (!r.ok) throw new Error(r.status); return r.json(); }).then((d) => {
    own = d.shapes || [];
    canDraw = !!d.canDraw;
    own.forEach(putShape);
    watchers.forEach((fn) => fn());
  }).catch(() => { loading = null; });
  return loading;
}

// putShape makes (or makes again) the symbols of a shape: bot- the body and the details, eyes-, and the drawn happy-, shut-, wow- (surprised), hey- (it has news), mad-, dizzy-, ask- and hurt- faces
export function putShape(shape) {
  rooms.delete(shape.id);
  if (!ownSprite) { ownSprite = hide(svg("svg", {})); document.body.append(ownSprite); }
  const path = (p) => {
    const paint = (v) => (!v ? "none" : p.role === "body" ? "currentColor" : p.role === "eyes" ? "var(--bot-eyes)" : v);
    return svg("path", { d: p.d, transform: p.m?.length === 6 ? `matrix(${p.m.join(" ")})` : null, "fill-rule": p.even ? "evenodd" : null,
      style: `fill:${paint(p.fill)};stroke:${paint(p.stroke)};stroke-width:${Number(p.width) || 0}` });
  };
  const at = shape.eyeAt || [];
  const half = Math.min(5.5, ...at.slice(1).map((e, i) => Math.max(2, Math.abs(e[0] - at[i][0]) / 2 - 1.5)));
  const lines = (width, d) => svg("path", { style: "fill:none;stroke:var(--bot-eyes)", "stroke-width": width, "stroke-linecap": "round", "stroke-linejoin": "round", d });
  const line = (draw) => lines(5, at.map(draw).join("") || "M0 0");
  const kinds = {
    bot: shape.parts.filter((p) => p.role !== "eyes").map(path), eyes: shape.parts.filter((p) => p.role === "eyes").map(path),
    happy: at.length ? [line(([x, y]) => `M${x - half} ${y + 3}q${half} -9 ${2 * half} 0`)] : [],
    shut: at.length ? [line(([x, y]) => `M${x - half} ${y}h${2 * half}`)] : [],
    hey: at.length ? [line(([x, y]) => `M${x - half} ${y + 3}q${half} -9 ${2 * half} 0`),
      svg("path", { style: "fill:var(--bot-eyes);stroke:var(--bot-eyes)", "stroke-width": 2.5, "stroke-linejoin": "round", d: heyPath(at) })] : [],
    wow: at.length ? [svg("path", { style: "fill:var(--bot-eyes)", d: wowPath(at) })] : [],
    mad: at.length ? [lines(4.6, madPath(at, half))] : [],
    dizzy: at.length ? [lines(2.6, dizzyPath(at))] : [],
    ask: [svg("use", { href: `#eyes-${shape.id}` }), ...(at.length ? [lines(3.6, askPath(at, half))] : [])],
    hurt: at.length ? [lines(4.6, hurtPath(at, half)), svg("g", { transform: plasterAt(at) }, PLASTER.map(([d, c]) => svg("path", { d, style: `fill:${c};stroke:#14171c;stroke-width:2.5;paint-order:stroke` })))] : [],
  };
  for (const [kind, nodes] of Object.entries(kinds)) {
    const id = `${kind}-${shape.id}`, symbol = svg("symbol", { id, viewBox: "0 0 100 100" }, nodes);
    const old = [...ownSprite.children].find((n) => n.id === id);
    if (old) old.replaceWith(symbol); else ownSprite.append(symbol);
  }
}

// eyeRoom: where the eyes of a shape may go: {room (roomOf), cx, cy: their middle}, read once from its own drawing; null until the sprite is here
const rooms = new Map();
export function eyeRoom(shape) {
  if (rooms.has(shape)) return rooms.get(shape);
  const parts = ["bot", "eyes"].map((kind) => document.getElementById(`${kind}-${shape}`));
  if (!parts[0] || !parts[1]) return null;
  const [body, eyes] = parts.map((symbol) => {
    const c = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
    c.canvas.width = c.canvas.height = 100;
    for (const p of symbol.querySelectorAll("path")) {
      c.setTransform(1, 0, 0, 1, 0, 0);
      const chain = [];
      for (let n = p; n !== symbol; n = n.parentNode) chain.unshift(n.transform?.baseVal.consolidate()?.matrix);
      for (const m of chain) if (m) c.transform(m.a, m.b, m.c, m.d, m.e, m.f);
      const d = new Path2D(p.getAttribute("d")), wide = parseFloat(p.style.strokeWidth) || 0;
      if (p.style.fill !== "none") c.fill(d, p.getAttribute("fill-rule") || "nonzero");
      if (wide && p.style.stroke && p.style.stroke !== "none") { c.lineWidth = wide; c.stroke(d); }
    }
    const { data } = c.getImageData(0, 0, 100, 100);
    return (x, y) => x >= 0 && y >= 0 && x < 100 && y < 100 && data[(y * 100 + x) * 4 + 3] > 127;
  });
  let x0 = 100, x1 = 0, y0 = 100, y1 = 0;
  for (let y = 0; y < 100; y++) for (let x = 0; x < 100; x++) if (eyes(x, y)) { x0 = Math.min(x0, x); x1 = Math.max(x1, x); y0 = Math.min(y0, y); y1 = Math.max(y1, y); }
  const out = { room: roomOf(body, eyes), cx: x1 < x0 ? 50 : (x0 + x1 + 1) / 2, cy: x1 < x0 ? 50 : (y0 + y1 + 1) / 2 };
  rooms.set(shape, out);
  return out;
}

export const botColors = (bot) => `--bot-body:${bot.body};--bot-eyes:${bot.eyes}`;

// edged: a body as dark (or as light) as the page gets a line around (.bot-edge); looked at again when the theme changes
let page = null;
export function edged(node, body) {
  page ||= (getComputedStyle(document.body).backgroundColor.match(/[\d.]+/g) || []).slice(0, 3).map(Number);
  node.classList.toggle("bot-edge", page.length === 3 && faint(rgbOf(body), page));
  return node;
}
new MutationObserver(() => {
  page = null;
  for (const n of document.querySelectorAll(".bot-mark")) edged(n, n.style.getPropertyValue("--bot-body"));
}).observe(document.documentElement, { attributes: true, attributeFilter: ["style", "data-theme"] });

// botMark: the shape on a tile tinted with its color; cls is the place's own class, which sizes it (style: more of it)
export function botMark(bot, cls, style = "") {
  needSprite();
  const rest = restOf(bot);
  return edged(el("span", { class: `${cls} bot-mark`, style: `${botColors(bot)};${style}`, "aria-hidden": "true" },
    svg("svg", { viewBox: "0 0 100 100", style: `transform:rotate(${rest.tilt}deg)` }, svg("use", { href: `#bot-${bot.shape}` }),
      svg("use", { href: `#eyes-${bot.shape}`, transform: `translate(${rest.x} ${rest.y})` }))), bot.body);
}

// botShape: only the shape, inside another drawing (the team canvas)
export function botShape(bot, x, y, size) {
  needSprite();
  const part = (kind) => svg("use", { href: `#${kind}-${bot.shape}`, x, y, width: size, height: size });
  return svg("g", { class: "bot-shape", style: botColors(bot) }, part("bot"), part("eyes"));
}
