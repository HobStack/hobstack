// shape-logic.js: the pure part of the user's own avatar shapes: an SVG's elements as paths, what each one is (body, eyes,
// detail, left out) and the finished shape for the server. No DOM (svg-import.js reads the file, shape-editor.js is the
// window); tested in scripts/jstest/shape.test.mjs. A part: {role, d, m, fill, stroke, width, even, box}, box = [x0, y0, x1, y1] where
// it is seen (after m).

export const ROLES = [["body", "Body"], ["eyes", "Eyes"], ["detail", "Detail"], ["out", "Leave out"]];

export const mul = (a, b) => [a[0] * b[0] + a[2] * b[1], a[1] * b[0] + a[3] * b[1], a[0] * b[2] + a[2] * b[3], a[1] * b[2] + a[3] * b[3],
  a[0] * b[4] + a[2] * b[5] + a[4], a[1] * b[4] + a[3] * b[5] + a[5]];
export const SAME = [1, 0, 0, 1, 0, 0];

// matrixOf: a transform attribute as one matrix
export function matrixOf(text) {
  let m = SAME;
  for (const [, name, args] of String(text || "").matchAll(/(matrix|translate|scale|rotate|skewX|skewY)\s*\(([^)]*)\)/g)) {
    const v = (args.match(/[-+]?(?:\d+\.?\d*|\.\d+)(?:e[-+]?\d+)?/gi) || []).map(Number), t = ((v[0] || 0) * Math.PI) / 180;
    const one = {
      matrix: () => (v.length === 6 ? v : SAME), translate: () => [1, 0, 0, 1, v[0] || 0, v[1] || 0],
      scale: () => [v[0] ?? 1, 0, 0, v[1] ?? v[0] ?? 1, 0, 0],
      rotate: () => mul(mul([1, 0, 0, 1, v[1] || 0, v[2] || 0], [Math.cos(t), Math.sin(t), -Math.sin(t), Math.cos(t), 0, 0]), [1, 0, 0, 1, -(v[1] || 0), -(v[2] || 0)]),
      skewX: () => [1, 0, Math.tan(t), 1, 0, 0], skewY: () => [1, Math.tan(t), 0, 1, 0, 0],
    }[name]();
    m = mul(m, one);
  }
  return m;
}

const ellipse = (cx, cy, rx, ry) => `M${cx - rx} ${cy}a${rx} ${ry} 0 1 0 ${2 * rx} 0a${rx} ${ry} 0 1 0 ${-2 * rx} 0z`;

// pathOf: any SVG shape as a path's d; "" = nothing to draw. get(name) reads an attribute.
export function pathOf(tag, get) {
  const n = (k) => parseFloat(get(k)) || 0;
  if (tag === "path") { const d = (get("d") || "").trim(); return /^[Mm][MmLlHhVvCcSsQqTtAaZz0-9eE+\-.,\s]*$/.test(d) ? d : ""; }
  if (tag === "circle") return n("r") > 0 ? ellipse(n("cx"), n("cy"), n("r"), n("r")) : "";
  if (tag === "ellipse") return n("rx") > 0 && n("ry") > 0 ? ellipse(n("cx"), n("cy"), n("rx"), n("ry")) : "";
  if (tag === "line") return `M${n("x1")} ${n("y1")}L${n("x2")} ${n("y2")}`;
  if (tag === "rect") {
    const [x, y, w, h] = ["x", "y", "width", "height"].map(n);
    if (w <= 0 || h <= 0) return "";
    const rx = Math.min(get("rx") ? n("rx") : n("ry"), w / 2), ry = Math.min(get("ry") ? n("ry") : n("rx"), h / 2);
    if (!rx || !ry) return `M${x} ${y}h${w}v${h}h${-w}z`;
    const a = (dx, dy) => `a${rx} ${ry} 0 0 1 ${dx} ${dy}`;
    return `M${x + rx} ${y}h${w - 2 * rx}${a(rx, ry)}v${h - 2 * ry}${a(-rx, ry)}h${2 * rx - w}${a(-rx, -ry)}v${2 * ry - h}${a(rx, -ry)}z`;
  }
  if (tag === "polygon" || tag === "polyline") {
    const v = (get("points") || "").match(/[-+]?(?:\d+\.?\d*|\.\d+)(?:e[-+]?\d+)?/gi) || [];
    if (v.length < 4) return "";
    const at = [];
    for (let i = 0; i + 1 < v.length; i += 2) at.push(`${v[i]} ${v[i + 1]}`);
    return `M${at.join("L")}${tag === "polygon" ? "z" : ""}`;
  }
  return "";
}

// cssRules: the simple rules of a <style> (.a, .b { fill: red }), as drawing programs export them -> [[selector, {prop: value}]]
export function cssRules(text) {
  const out = [];
  for (const [, sel, body] of String(text).replace(/\/\*[\s\S]*?\*\//g, "").matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    for (const s of sel.split(",")) if (/^[.#]?[\w-]+$/.test(s.trim())) out.push([s.trim(), declarations(body)]);
  }
  return out;
}
export function declarations(text) {
  const out = {};
  for (const one of String(text || "").split(";")) {
    const i = one.indexOf(":");
    if (i > 0) out[one.slice(0, i).trim().toLowerCase()] = one.slice(i + 1).replace(/!important/, "").trim();
  }
  return out;
}

export function boxUnder(m, x, y, w, h) {
  const at = [[x, y], [x + w, y], [x, y + h], [x + w, y + h]].map(([a, b]) => [m[0] * a + m[2] * b + m[4], m[1] * a + m[3] * b + m[5]]);
  const xs = at.map((p) => p[0]), ys = at.map((p) => p[1]);
  return [Math.min(...xs), Math.min(...ys), Math.max(...xs), Math.max(...ys)];
}
const wide = (b) => b[2] - b[0], tall = (b) => b[3] - b[1];
const midX = (b) => (b[0] + b[2]) / 2, midY = (b) => (b[1] + b[3]) / 2;
const union = (boxes) => boxes.reduce((a, b) => [Math.min(a[0], b[0]), Math.min(a[1], b[1]), Math.max(a[2], b[2]), Math.max(a[3], b[3])]);
const light = (hex) => { const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)); return r * 0.299 + g * 0.587 + b * 0.114; };
const colorOf = (p) => p.fill || p.stroke;

// guessRoles gives every part without a role one: a background behind everything is left out, the largest part and those of
// its color are the body, the pair of small matching parts side by side the eyes, the rest details. view = the file's own box.
export function guessRoles(parts, view = null) {
  const free = () => parts.filter((p) => !p.role);
  if (view && parts.length > 1 && !parts[0].role && parts[0].plain && wide(parts[0].box) >= wide(view) * 0.98 && tall(parts[0].box) >= tall(view) * 0.98) parts[0].role = "out";
  const left = free();
  if (!left.length) return parts;
  const area = (p) => wide(p.box) * tall(p.box);
  const big = left.reduce((a, b) => (area(b) > area(a) ? b : a));
  const whole = union(left.map((p) => p.box)), size = wide(whole) * tall(whole);
  if (!parts.some((p) => p.role === "eyes")) {
    let best = null;
    const small = left.filter((p) => p !== big && colorOf(p) !== colorOf(big) && area(p) < size * 0.08);
    small.forEach((a, i) => small.slice(i + 1).forEach((b) => {
      const like = Math.abs(wide(a.box) - wide(b.box)) < 0.35 * Math.max(wide(a.box), wide(b.box)) && Math.abs(tall(a.box) - tall(b.box)) < 0.35 * Math.max(tall(a.box), tall(b.box));
      const level = Math.abs(midY(a.box) - midY(b.box)) < 0.1 * tall(whole), apart = Math.abs(midX(a.box) - midX(b.box)) > Math.max(wide(a.box), wide(b.box)) * 0.9;
      if (!like || !level || !apart || colorOf(a) !== colorOf(b)) return;
      // eyes contrast with the face more than cheeks or ears do; of a white and its pupil, the pupil
      const score = Math.abs(light(colorOf(a)) - light(colorOf(big))) - (area(a) / size) * 400;
      if (!best || score > best.score) best = { score, pair: [a, b] };
    }));
    for (const p of best?.pair || []) p.role = "eyes";
  }
  for (const p of free()) p.role = colorOf(p) === colorOf(big) ? "body" : "detail";
  return parts;
}

// eyeCenters: the middle of each eye; one wide part holds both, parts over each other are one eye
export function eyeCenters(boxes) {
  if (boxes.length === 1 && wide(boxes[0]) > tall(boxes[0]) * 1.8) {
    const [b] = boxes;
    return [[b[0] + wide(b) * 0.18, midY(b)], [b[2] - wide(b) * 0.18, midY(b)]];
  }
  const eyes = [];
  for (const b of [...boxes].sort((a, c) => midX(a) - midX(c))) {
    const same = eyes.find((e) => midX(b) <= e[2] && midX(b) >= e[0] && midY(b) <= e[3] && midY(b) >= e[1]);
    if (same) Object.assign(same, union([same, b])); else eyes.push([...b]);
  }
  return eyes.slice(0, 4).map((b) => [midX(b), midY(b)]);
}

export const DRAWN = { on: false, y: 45, gap: 24, size: 8 }; // the eyes HobStack draws on a shape without its own

const round = (v, n) => Number(v.toFixed(n));

// buildShape: the shape as the server takes it, fitted into the 100 x 100 of the built-in ones, standing on the same line.
// drawn.on = its eyes are plain ones at y, gap apart.
export function buildShape({ name, parts, drawn = DRAWN }) {
  const used = parts.filter((p) => p.role !== "out" && !(drawn.on && p.role === "eyes"));
  if (!used.length) return { name, parts: [], eyeAt: [] };
  const box = union(used.map((p) => p.box));
  const k = 90 / Math.max(wide(box), tall(box), 1e-6);
  const fit = [k, 0, 0, k, 50 - k * midX(box), Math.min(95 - k * box[3], 50 - k * midY(box) + 8)];
  const out = used.map((p) => {
    const part = { role: p.role, d: p.d, m: mul(fit, p.m || SAME).map((v) => round(v, 5)), fill: p.fill || "", stroke: p.stroke || "" };
    if (part.stroke) part.width = round(p.width || 1, 3);
    if (p.even) part.even = true;
    return part;
  });
  let eyeAt = eyeCenters(used.filter((p) => p.role === "eyes").map((p) => boxUnder(fit, p.box[0], p.box[1], wide(p.box), tall(p.box))));
  if (drawn.on) {
    eyeAt = [[50 - drawn.gap / 2, drawn.y], [50 + drawn.gap / 2, drawn.y]];
    for (const [x, y] of eyeAt) out.push({ role: "eyes", d: ellipse(x, y, round(drawn.size * 0.62, 2), drawn.size), m: [], fill: "#000000", stroke: "" });
  }
  return { name, parts: out, eyeAt: eyeAt.map(([x, y]) => [round(Math.min(100, Math.max(0, x)), 1), round(Math.min(100, Math.max(0, y)), 1)]) };
}

// problemOf: why it cannot be an avatar yet, "" = it can
export function problemOf(shape) {
  if (!shape.parts.some((p) => p.role !== "eyes")) return "Mark at least one part as body.";
  if (!shape.name.trim()) return "Give the shape a name.";
  return "";
}

// nameOf: a shape's first name, from its file
export const nameOf = (file) => (String(file || "").replace(/\.svg$/i, "").replace(/^\d+[-_ ]+/, "").replace(/[-_\s]+/g, " ").trim().slice(0, 40)) || "My shape";
