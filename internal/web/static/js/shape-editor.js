// shape-editor.js: "What is what" in the avatar window: the parts of an uploaded or drawn SVG, each marked as body, eyes, detail or
// left out by a click in the drawing, and the shape's name. The rules are in shape-logic.js.
import { el, svg } from "./ui.js";
import { putShape } from "./bot.js";
import { ROLES, buildShape, problemOf, DRAWN } from "./shape-logic.js";

// shapeEditor: raw = {name, parts}, say = a line about the file, colors() = {body, eyes} now, onChange(shape, problem) after each
// change; the shape is also put in the page as "edit". -> {node, focus, draw, shape()}
export function shapeEditor({ name, parts, say = "", colors, onChange }) {
  const drawn = { ...DRAWN, on: !parts.some((p) => p.role === "eyes") };
  let brush = "eyes", shape = null;

  const title = el("input", { type: "text", maxlength: 40, value: name, oninput: () => change() });
  const brushes = ROLES.map(([role, label]) => el("button", { type: "button", class: `bot-brush ${role}`, onclick: () => { brush = role; marks(); } }, el("i", {}), label));
  const box = parts.reduce((b, p) => [Math.min(b[0], p.box[0]), Math.min(b[1], p.box[1]), Math.max(b[2], p.box[2]), Math.max(b[3], p.box[3])], [Infinity, Infinity, -Infinity, -Infinity]);
  const pad = Math.max(box[2] - box[0], box[3] - box[1]) * 0.04;
  const nodes = parts.map((p, i) => {
    const paint = () => { p.role = p.role === brush ? (brush === "body" ? "detail" : "body") : brush; if (p.role === "eyes") drawn.on = false; change(); };
    return svg("path", { d: p.d, transform: `matrix(${p.m.join(" ")})`, "fill-rule": p.even ? "evenodd" : null, tabindex: 0, role: "button",
      onclick: paint, onkeydown: (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); paint(); } } }, svg("title", {}, `Part ${i + 1}`));
  });
  const stage = svg("svg", { class: "bot-stage", viewBox: `${box[0] - pad} ${box[1] - pad} ${box[2] - box[0] + 2 * pad} ${box[3] - box[1] + 2 * pad}` }, nodes);

  const own = el("input", { type: "checkbox", onchange: () => { drawn.on = own.checked; change(); } });
  const slide = (label, key, min, max) => {
    const input = el("input", { type: "range", min, max, step: 1, value: drawn[key], "aria-label": `Eyes: ${label.toLowerCase()}`, oninput: () => { drawn[key] = Number(input.value); change(); } });
    return el("label", { class: "bot-slide" }, label, input);
  };
  const slides = el("div", { class: "bot-slides" }, slide("Height", "y", 10, 90), slide("Apart", "gap", 8, 60), slide("Size", "size", 3, 16));

  const node = el("div", { class: "bot-main" },
    say ? el("p", { class: "bot-say" }, say) : null,
    el("div", { class: "field" }, el("span", { class: "label" }, "What is what"),
      el("p", { class: "bot-say" }, "Choose what to mark, then click the parts of the drawing. The body and the eyes take your colors, the eyes move; a detail keeps its color."),
      el("div", { class: "bot-brushes", role: "group", "aria-label": "Mark parts as" }, brushes), stage),
    el("div", { class: "field" }, el("label", { class: "bot-check" }, own, "Draw the eyes for me"), slides),
    el("label", { class: "field" }, el("span", { class: "label" }, "Name"), title));

  function marks() {
    const c = colors();
    brushes.forEach((b, i) => b.setAttribute("aria-pressed", String(ROLES[i][0] === brush)));
    node.style.setProperty("--bot-body", c.body);
    node.style.setProperty("--bot-eyes", c.eyes);
    parts.forEach((p, i) => {
      const color = p.role === "body" ? c.body : p.role === "eyes" ? c.eyes : null;
      nodes[i].setAttribute("style", `fill:${p.fill ? color || p.fill : "none"};stroke:${p.stroke ? color || p.stroke : "none"};stroke-width:${p.width || 0}`);
      nodes[i].setAttribute("class", `bot-part ${p.role === "eyes" && drawn.on ? "out" : p.role}`);
      nodes[i].setAttribute("aria-label", `Part ${i + 1}: ${ROLES.find(([r]) => r === p.role)[1].toLowerCase()}`);
    });
    own.checked = drawn.on;
    slides.hidden = !drawn.on;
  }
  function change() {
    marks();
    shape = buildShape({ name: title.value, parts, drawn });
    putShape({ ...shape, id: "edit" });
    onChange(shape, problemOf(shape));
  }
  return { node, focus: () => brushes[1].focus(), draw: marks, start: change, shape: () => shape };
}
