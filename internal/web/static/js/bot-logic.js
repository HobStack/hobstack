// bot-logic.js: the pure part of the agents' avatars (bot.js): "bot:<shape>:<body color>:<eyes color>", for an agent
// (agents.avatar) or the assistant (app.json). No DOM; tested in scripts/jstest/bot.test.mjs.

// SHAPES: the symbols of agent-shapes.svg, in its order (scripts/agent-icons.mjs)
export const SHAPES = ["antenna", "terminal", "triangle", "hexagon", "diamond", "capsule", "tv", "octagon", "dome", "cloud", "droplet", "flame",
  "star", "apple-leaf", "mushroom", "crescent", "pebble", "flower", "cat", "bunny", "bear", "fox", "frog", "owl", "chick", "octopus", "bat",
  "ghost", "crown", "wizard", "headphones", "mug", "rocket", "heart", "acorn", "speech"];

// SOFT_COLORS: the recommended bodies, muted and equally light (OKLCH 0.78 / 0.075), so none shouts beside the others;
// the same list as avatars.go leadBodies. BODY_COLORS: the vivid ones.
export const SOFT_COLORS = ["#d0b380", "#dfaa8d", "#e4a5a4", "#dca4c1", "#c6aadc", "#a9b4e8", "#88c0e1", "#85c7b2", "#acc08c"];
export const BODY_COLORS = ["#ffb340", "#f2967c", "#f07a6e", "#f0a3c4", "#c79bf2", "#8c9eff", "#7cc4f2", "#5fd0a8", "#b5d86a", "#f4f1ea", "#9aa4b2", "#3a414d"];
export const EYE_COLORS = ["#14171c", "#ffffff", "#ffb340", "#f07a6e", "#8c9eff", "#5fd0a8"];

// isOwn: a shape the user added (avatar-shapes.js), by its id
export const isOwn = (shape) => /^my-[0-9a-f]{12}$/.test(shape);

// wowPath: the surprised face: eyes wide open and round, a small open mouth under them. at = the middle of each eye.
// (scripts/agent-icons.mjs draws the built-in shapes' with it)
export function wowPath(at) {
  const gap = at.length > 1 ? Math.min(...at.slice(1).map((e, i) => Math.abs(e[0] - at[i][0]))) : 24;
  const oval = (x, y, rx, ry) => `M${(x - rx).toFixed(1)} ${y.toFixed(1)}a${rx.toFixed(1)} ${ry.toFixed(1)} 0 1 0 ${(2 * rx).toFixed(1)} 0a${rx.toFixed(1)} ${ry.toFixed(1)} 0 1 0 ${(-2 * rx).toFixed(1)} 0z`;
  const r = Math.max(3, Math.min(7.5, gap / 2 - 1.6));
  const mid = (i) => at.reduce((s, e) => s + e[i], 0) / at.length;
  return at.map(([x, y]) => oval(x, y - 2, r, r * 1.25)).join("") + oval(mid(0), mid(1) + r * 1.25 + 6, r * 0.5, r * 0.62);
}

// heyPath: the open smile of the face with news, under the happy eyes. at = the middle of each eye.
export function heyPath(at) {
  const mid = (i) => at.reduce((s, e) => s + e[i], 0) / at.length;
  const gap = at.length > 1 ? Math.abs(at.at(-1)[0] - at[0][0]) : 20;
  const r = Math.max(5, Math.min(9, gap * 0.36)), k = (r * 1.25).toFixed(1);
  return `M${(mid(0) - r).toFixed(1)} ${(mid(1) + 8).toFixed(1)}h${(2 * r).toFixed(1)}c0 ${k} ${(-0.45 * r).toFixed(1)} ${k} ${(-r).toFixed(1)} ${k}s${(-r).toFixed(1)} 0 ${(-r).toFixed(1)} -${k}z`;
}

// madPath: annoyed by too many clicks: slanted eyes, the corners of the mouth down. Lines, as dizzyPath's. half = an eye's half width
export function madPath(at, half) {
  const mid = (i) => at.reduce((s, e) => s + e[i], 0) / at.length;
  const line = (a) => a.map((v) => v.toFixed(1)).join(" ");
  return at.map(([x, y]) => { const d = x <= mid(0) ? 3.5 : -3.5; return `M${line([x - half, y - d])}L${line([x + half, y + d])}`; }).join("")
    + `M${line([mid(0) - 5, mid(1) + 15])}q5 -6 10 0`;
}

// askPath: the raised brow over the right eye, of the one who has a question; the other brow stays low. Lines. half = an eye's half width
export function askPath(at, half) {
  const [x, y] = at.at(-1), [x0, y0] = at[0], v = (n) => n.toFixed(1);
  return `M${v(x - half)} ${v(y - 14)}q${v(half)} -7 ${v(2 * half)} -1` + (at.length > 1 ? `M${v(x0 - half)} ${v(y0 - 11.5)}h${v(2 * half)}` : "");
}

// hurtPath: its last run failed: sad eyes, the corners of the mouth down. Lines
export function hurtPath(at, half) {
  const mid = (i) => at.reduce((s, e) => s + e[i], 0) / at.length;
  const line = (a) => a.map((v) => v.toFixed(1)).join(" ");
  return at.map(([x, y]) => { const d = x <= mid(0) ? -3 : 3; return `M${line([x - half, y - d])}L${line([x + half, y + d])}`; }).join("")
    + `M${line([mid(0) - 4.5, mid(1) + 14])}q4.5 -5 9 0`;
}

// plaster: the sticking plaster over its right eye: where it goes, and its parts [path, color]
export const plasterAt = (at) => `translate(${(at.at(-1)[0] - 1).toFixed(1)} ${(at.at(-1)[1] - 18).toFixed(1)}) rotate(-20)`;
export const PLASTER = [["M-8 -4.5h16a4.5 4.5 0 0 1 0 9h-16a4.5 4.5 0 0 1 0 -9z", "#f8efdc"], ["M-3.5 -4.5h7v9h-7z", "#d9b48a"]];

// dizzyPath: spun around: spirals for eyes, a wavy mouth
export function dizzyPath(at) {
  const gap = at.length > 1 ? Math.min(...at.slice(1).map((e, i) => Math.abs(e[0] - at[i][0]))) : 24;
  const r = Math.max(3.5, Math.min(8, gap / 2 - 1.5)), steps = 26, mid = (i) => at.reduce((s, e) => s + e[i], 0) / at.length;
  const spiral = ([x, y]) => Array.from({ length: steps + 1 }, (_, i) => { const a = (i / steps) * Math.PI * 4.4, k = (i / steps) * r;
    return `${i ? "L" : "M"}${(x + Math.cos(a) * k).toFixed(1)} ${(y + Math.sin(a) * k).toFixed(1)}`; }).join("");
  return at.map(spiral).join("") + `M${(mid(0) - 7).toFixed(1)} ${(mid(1) + r + 8).toFixed(1)}q3.5 -5 7 0t7 0`;
}

// parseBot -> {shape, body, eyes}, or null when the value is not one of ours (nothing else reaches a style)
export function parseBot(value) {
  const m = typeof value === "string" ? /^bot:([a-z0-9-]+):(#[0-9a-f]{6}):(#[0-9a-f]{6})$/.exec(value) : null;
  return m && (SHAPES.includes(m[1]) || isOwn(m[1])) ? { shape: m[1], body: m[2], eyes: m[3] } : null;
}
export const botValue = (b) => `bot:${b.shape}:${b.body}:${b.eyes}`;

// eyesFor: dark eyes on a light body, white ones on a dark body
export function eyesFor(body) {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(body.slice(i, i + 2), 16));
  return r * 0.299 + g * 0.587 + b * 0.114 > 110 ? EYE_COLORS[0] : EYE_COLORS[1];
}

// nextShape: the arrows in a grid of count shapes, cols on a row -> the new index (the same one at the edge), -1 = another key
export function nextShape(at, key, cols, count) {
  const step = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: cols, ArrowUp: -cols }[key];
  if (!step) return -1;
  const to = at + step;
  return to < 0 || to >= count ? at : to;
}

// faint: a color too close to the background to be seen on it (WCAG contrast under 1.7). a, b = [r, g, b], 0..255
export function faint(a, b) {
  const light = (c) => { const [r, g, u] = c.map((v) => { v /= 255; return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }); return 0.2126 * r + 0.7152 * g + 0.0722 * u; };
  const [x, y] = [light(a), light(b)];
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05) < 1.7;
}
// roomOf: how far the eyes of a shape may go from their place and stay inside it with a little body around, in ROOMS directions,
// from the right clockwise. body, eyes = (x, y) => is it there, over the shape's 100 x 100. null = it has no eyes
const ROOMS = 32, ROOM_MAX = 18, ROOM_EDGE = 3;
export function roomOf(body, eyes) {
  const edge = [];
  for (let y = 0; y < 100; y++) for (let x = 0; x < 100; x++)
    if (eyes(x, y) && !(eyes(x - 1, y) && eyes(x + 1, y) && eyes(x, y - 1) && eyes(x, y + 1))) edge.push([x, y]);
  if (!edge.length) return null;
  const around = [[0, 0], ...Array.from({ length: 8 }, (_, i) => [Math.cos(i * Math.PI / 4) * ROOM_EDGE, Math.sin(i * Math.PI / 4) * ROOM_EDGE])];
  const fits = (dx, dy) => edge.every(([x, y]) => around.every(([a, b]) => body(Math.round(x + dx + a), Math.round(y + dy + b))));
  const far = Array.from({ length: ROOMS }, (_, i) => {
    const a = (i / ROOMS) * Math.PI * 2;
    let r = 0;
    while (r < ROOM_MAX && fits(Math.cos(a) * (r + 1), Math.sin(a) * (r + 1))) r++;
    return Math.max(r, 4); // eyes at the very edge still move
  });
  // no sudden steps from one direction to the next
  return far.map((r, i) => Math.min(r, (far.at(i - 1) + r + far[(i + 1) % ROOMS]) / 3 + 1));
}

// restOf: how an avatar stands when nothing happens, its own and always the same: the head leans to one side (tilt, degrees) and
// the eyes look past you (x, y in the shape's 100 units), so a row of them does not look like copies
export function restOf(bot) {
  let h = 2166136261;
  for (const c of `${bot.shape}:${bot.body}`) h = Math.imul(h ^ c.charCodeAt(0), 16777619);
  const next = () => { h = Math.imul(h ^ (h >>> 15), 2246822507); h ^= h >>> 13; return (h >>> 0) / 4294967296; };
  next();
  const one = (v) => Math.round(v * 10) / 10, side = () => (next() < 0.5 ? -1 : 1);
  return { tilt: one(side() * (14 + next() * 10)), x: one(side() * (5 + next() * 3)), y: one(next() < 0.75 ? -4 - next() * 4 : 2 + next() * 2) };
}

export const rgbOf = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
