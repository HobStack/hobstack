// svg-import.js: takes an SVG file apart into the parts of shape-logic.js. The file itself never enters the page: it is parsed
// apart (scripts in it do not run, nothing it links is loaded) and only its shapes' paths, numbers and plain colors are read.
import { svg } from "./ui.js";
import { matrixOf, mul, SAME, pathOf, cssRules, declarations, boxUnder } from "./shape-logic.js";

export const MAX_FILE = 1 << 20;
const PROPS = ["fill", "stroke", "stroke-width", "fill-rule", "color", "display", "visibility", "opacity", "fill-opacity", "stroke-opacity"];
const INHERITED = new Set(["fill", "stroke", "stroke-width", "fill-rule", "color", "visibility"]);
const SHAPE_TAGS = new Set(["path", "circle", "ellipse", "rect", "line", "polygon", "polyline"]);

const pen = document.createElement("canvas").getContext("2d");
// hex: any CSS color as #rrggbb ("" = none or fully clear)
function hex(color) {
  if (!color || color === "none" || color === "transparent") return "";
  pen.fillStyle = "#010203";
  pen.fillStyle = color;
  const got = pen.fillStyle;
  if (got[0] === "#") return got === "#010203" && !/^#010203$/i.test(color) ? "#000000" : got;
  const [r, g, b, a] = got.match(/[\d.]+/g).map(Number);
  return a === 0 ? "" : `#${[r, g, b].map((v) => Math.round(v).toString(16).padStart(2, "0")).join("")}`;
}

// readSvg -> {parts (roles only where the file says: the shapes a mask cuts out), view, skipped: what could not be read}
export function readSvg(text) {
  const doc = new DOMParser().parseFromString(text, "image/svg+xml");
  const root = doc.documentElement;
  if (doc.querySelector("parsererror") || root.localName !== "svg") throw new Error("This is not an SVG file.");
  const rules = [...doc.querySelectorAll("style")].flatMap((s) => cssRules(s.textContent));
  const byId = (id) => [...doc.querySelectorAll("[id]")].find((n) => n.id === id);
  const parts = [], skipped = new Set();

  // styleOf: attributes < rules < style="", over what the parent gives
  function styleOf(node, parent) {
    const own = {};
    for (const k of PROPS) if (node.hasAttribute(k)) own[k] = node.getAttribute(k).trim();
    const classes = (node.getAttribute("class") || "").split(/\s+/);
    for (const [sel, set] of rules) if (sel === node.localName || (sel[0] === "." && classes.includes(sel.slice(1))) || (sel[0] === "#" && sel.slice(1) === node.id)) Object.assign(own, set);
    Object.assign(own, declarations(node.getAttribute("style")));
    const out = {};
    for (const k of PROPS) {
      const v = own[k] === "inherit" ? undefined : own[k];
      out[k] = v ?? (INHERITED.has(k) ? parent[k] : undefined);
    }
    return out;
  }

  function paint(value, style) {
    if (value === "currentColor") return hex(style.color) || "#000000";
    const link = /^url\(["']?#([^"')]+)["']?\)/.exec(value || "");
    if (!link) return hex(value);
    let from = byId(link[1]); // a gradient: its middle color
    for (let i = 0; i < 4 && from && !from.querySelector("stop"); i++) from = byId((from.getAttribute("href") || from.getAttribute("xlink:href") || "").slice(1));
    const stops = [...(from?.querySelectorAll("stop") || [])];
    if (!stops.length) { skipped.add("patterns"); return "#888888"; }
    skipped.add("gradients (one color instead)");
    const stop = stops[Math.floor(stops.length / 2)];
    return hex(stop.getAttribute("stop-color") || declarations(stop.getAttribute("style"))["stop-color"] || "#000000") || "#888888";
  }

  function walk(node, m, parent, role, depth) {
    if (depth > 24 || parts.length > 400) return;
    const tag = node.localName;
    if (["defs", "style", "title", "desc", "metadata", "symbol", "mask", "clipPath", "linearGradient", "radialGradient", "script", "namedview"].includes(tag) && depth && role !== "inside") return;
    const style = styleOf(node, parent);
    if (style.display === "none" || style.visibility === "hidden" || parseFloat(style.opacity ?? 1) === 0) return;
    const here = mul(m, matrixOf(node.getAttribute("transform")));
    if (SHAPE_TAGS.has(tag)) {
      const d = pathOf(tag, (k) => node.getAttribute(k));
      const fill = tag === "line" || parseFloat(style["fill-opacity"] ?? 1) === 0 ? "" : paint(style.fill, style);
      const stroke = parseFloat(style["stroke-opacity"] ?? 1) === 0 ? "" : paint(style.stroke, style);
      const width = parseFloat(style["stroke-width"] ?? 1) || 0;
      if (d && (fill || (stroke && width))) {
        parts.push({ d, m: here, fill, stroke: width ? stroke : "", width, even: style["fill-rule"] === "evenodd", plain: tag === "rect", ...(role === "eyes" ? { role } : {}) });
      }
    } else if (tag === "use") {
      const target = byId((node.getAttribute("href") || node.getAttribute("xlink:href") || "").slice(1));
      const at = mul(here, [1, 0, 0, 1, parseFloat(node.getAttribute("x")) || 0, parseFloat(node.getAttribute("y")) || 0]);
      if (target && !target.contains(node)) {
        if (target.localName === "symbol") for (const c of target.children) walk(c, at, style, role, depth + 1);
        else walk(target, at, style, role, depth + 1);
      }
    } else if (["svg", "g", "a", "switch"].includes(tag)) {
      for (const c of node.children) walk(c, here, style, role, depth + 1);
    } else if (["text", "image", "foreignObject"].includes(tag)) skipped.add(tag === "text" ? "text" : "pictures");
    if (node.hasAttribute("filter")) skipped.add("effects");
    if (node.hasAttribute("clip-path")) skipped.add("clipping");
    // a mask: what it paints black is cut out of the shape, and in a mascot that is its eyes
    const mask = byId(/^url\(["']?#([^"')]+)/.exec(node.getAttribute("mask") || "")?.[1]);
    if (mask && role !== "eyes") {
      const first = parts.length;
      for (const c of mask.children) walk(c, here, { fill: "#ffffff" }, "eyes", depth + 1);
      const cut = parts.splice(first).filter((p) => p.fill === "#000000");
      parts.push(...cut);
    }
  }
  walk(root, SAME, { fill: "#000000", stroke: "none", "stroke-width": "1", color: "#000000" }, "", 0);
  if (!parts.length) throw new Error("No shapes found in this SVG" + (skipped.size ? ` (it has only ${[...skipped].join(", ")})` : "") + ".");
  if (parts.length > 80) throw new Error(`This SVG has ${parts.length > 400 ? "over 400" : parts.length} shapes; an avatar can have at most 80. Simplify or join them first.`);
  const v = (root.getAttribute("viewBox") || "").trim().split(/[\s,]+/).map(Number);
  const view = v.length === 4 && v.every(Number.isFinite) ? v : [0, 0, parseFloat(root.getAttribute("width")) || 0, parseFloat(root.getAttribute("height")) || 0];
  return { parts: measure(parts), view: view[2] && view[3] ? [view[0], view[1], view[0] + view[2], view[1] + view[3]] : null, skipped: [...skipped] };
}

// measure fills each part's box (the browser knows how large a path is), and drops those with no size
export function measure(parts) {
  const paths = parts.map((p) => svg("path", { d: p.d }));
  const stage = svg("svg", { width: 100, height: 100, viewBox: "0 0 100 100", "aria-hidden": "true", style: "position:absolute;left:-999px;top:0;visibility:hidden" }, paths);
  document.body.append(stage);
  try {
    parts.forEach((p, i) => {
      const b = paths[i].getBBox(), edge = p.stroke ? (p.width || 1) / 2 : 0;
      p.box = boxUnder(p.m || SAME, b.x - edge, b.y - edge, b.width + 2 * edge, b.height + 2 * edge);
    });
  } finally { stage.remove(); }
  return parts.filter((p) => p.box[2] - p.box[0] > 1e-6 && p.box[3] - p.box[1] > 1e-6);
}
