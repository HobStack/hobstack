// shape-draw.js: "Describe it" in the avatar window: Claude draws a few variants (POST /api/avatar-drawings), the user takes one.
import { api } from "./api.js";
import { el } from "./ui.js";
import { botMark, putShape } from "./bot.js";

const waiting = new Set(); // what looks again when a drawing ends
export function drawingEnded(id) { for (const fn of waiting) fn(id); }

let last = null; // the last drawing's answer: it is still there when the window is opened again

// drawView: from = the shape to change (null = a new one), onTake(variant) = the user chose one. -> {node, focus, destroy}
export function drawView({ from = null, onTake }) {
  let id = "", busy = false, closed = false;
  const ask = el("textarea", { rows: 3, maxlength: 500, placeholder: from ? "What should change? For example: bigger ears, a small hat" : "For example: a sleepy owl with a scarf, round and friendly" });
  const go = el("button", { type: "button", class: "btn primary", onclick: start }, "Draw");
  const stop = el("button", { type: "button", class: "btn", hidden: true, onclick: () => api(`/api/avatar-drawings/${id}/stop`, { method: "POST" }).catch(() => {}) }, "Stop");
  const state = el("p", { class: "bot-say", role: "status" });
  const grid = el("div", { class: "bot-variants" });
  const node = el("div", { class: "bot-main" },
    el("label", { class: "field" }, el("span", { class: "label" }, from ? `Change “${from.name}”` : "Describe the avatar"), ask),
    el("div", { class: "bot-row" }, go, stop, state), grid);
  ask.addEventListener("keydown", (e) => { if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) { e.preventDefault(); start(); } });

  function say(text, bad = false) { state.textContent = text; state.classList.toggle("bad", bad); }
  function setBusy(on) { busy = on; go.disabled = ask.disabled = on; stop.hidden = !on; node.classList.toggle("drawing", on); }

  function show(variants) {
    grid.replaceChildren(...variants.map((v, i) => {
      const shape = { ...v, id: `try-${i}` };
      putShape(shape);
      return el("button", { type: "button", class: "bot-variant", title: `Take ${v.name}`, onclick: () => onTake(v) },
        botMark({ shape: shape.id, body: v.body, eyes: v.eyes }, "bot-try"), el("span", {}, v.name));
    }));
  }

  async function start() {
    const text = ask.value.trim();
    if (busy) return;
    if (!text) { ask.focus(); return; }
    id = "";
    setBusy(true);
    grid.replaceChildren();
    say("Drawing 3 variants. Usually under a minute…");
    try {
      const d = await api("/api/avatar-drawings", { method: "POST", body: { ask: text, from: from ? { name: from.name, parts: from.parts, eyeAt: from.eyeAt } : undefined } });
      id = d.id;
      look();
    } catch (err) { setBusy(false); say(err.message, true); }
  }

  async function look(ended = id) {
    if (closed || !id || ended !== id && ended !== undefined) return;
    try {
      const d = await api(`/api/avatar-drawings/${id}`);
      if (closed || d.id !== id || d.status === "running") return;
      setBusy(false);
      say(d.status === "ready" ? "Take one; you can still change its colors and parts." : d.status === "stopped" ? "Stopped." : d.error, d.status === "failed");
      last = d.status === "ready" ? d.variants : last;
      show(d.variants || []);
    } catch (err) { setBusy(false); say(err.message, true); }
  }
  const ended = (which) => look(which);
  waiting.add(ended);
  if (last && !from) { show(last); say("From your last description."); }
  return { node, focus: () => ask.focus(), destroy: () => {
    closed = true;
    waiting.delete(ended);
    if (busy && id) api(`/api/avatar-drawings/${id}/stop`, { method: "POST" }).catch(() => {});
  } };
}
