// bot-logic.js: the pure part of the agents' avatars (bot.js): "bot:<shape>:<body color>:<eyes color>", for an agent
// (agents.avatar) or the assistant (app.json). No DOM; tested in scripts/jstest/bot.test.mjs.

// SHAPES: the symbols of agent-shapes.svg, in its order (scripts/agent-icons.mjs)
export const SHAPES = ["antenna", "terminal", "triangle", "hexagon", "diamond", "capsule", "tv", "octagon", "dome", "cloud", "droplet", "flame",
  "star", "apple-leaf", "mushroom", "crescent", "pebble", "flower", "cat", "bunny", "bear", "fox", "frog", "owl", "chick", "octopus", "bat",
  "ghost", "crown", "wizard", "headphones", "mug", "rocket", "heart", "acorn", "speech"];

export const BODY_COLORS = ["#ffb340", "#f2967c", "#f07a6e", "#f0a3c4", "#c79bf2", "#8c9eff", "#7cc4f2", "#5fd0a8", "#b5d86a", "#f4f1ea", "#9aa4b2", "#3a414d"];
export const EYE_COLORS = ["#14171c", "#ffffff", "#ffb340", "#f07a6e", "#8c9eff", "#5fd0a8"];

// isOwn: a shape the user added (avatar-shapes.js), by its id
export const isOwn = (shape) => /^my-[0-9a-f]{12}$/.test(shape);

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
export const rgbOf = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
