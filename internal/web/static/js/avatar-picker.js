// avatar-picker.js: the window where an agent's or the assistant's avatar is chosen: the shape, the body's color, the eyes'
// color, seen as they change. Stable theme hook: .bot-picker.
import { api } from "./api.js";
import { el, toast } from "./ui.js";
import { botMark } from "./bot.js";
import { liveMark } from "./bot-live.js";
import { SHAPES, BODY_COLORS, EYE_COLORS, parseBot, botValue, eyesFor, nextShape } from "./bot-logic.js";
import { refreshTabs } from "./project-tabs.js";
import { projectsChanged } from "./project-cache.js";

// pickAvatar: name = whose it is, value = the current one. onSave(value) saves it ("" = back to the letter / star) and may
// throw: the window then stays open. clear = the label of the button that takes the avatar off.
export function pickAvatar({ name, value, onSave, clear = "Use the letter" }) {
  const before = document.activeElement;
  const had = parseBot(value);
  const body = BODY_COLORS[Math.floor(Math.random() * 9)];
  const bot = had ? { ...had } : { shape: SHAPES[Math.floor(Math.random() * SHAPES.length)], body, eyes: eyesFor(body) };
  let ownEyes = !!had; // the user chose the eyes: a new body color no longer changes them
  let busy = false;

  const face = el("div", { class: "bot-preview" });
  const shapes = SHAPES.map((shape, i) => el("button", { type: "button", class: "bot-shape-btn", role: "radio", title: shape.replace("-", " "), "aria-label": shape.replace("-", " "),
    onclick: () => { bot.shape = shape; draw(); },
    onkeydown: (e) => {
      const cols = getComputedStyle(grid).gridTemplateColumns.split(" ").length;
      const to = nextShape(i, e.key, cols, SHAPES.length);
      if (to < 0) return;
      e.preventDefault();
      bot.shape = SHAPES[to];
      draw();
      shapes[to].focus();
    } }));
  const grid = el("div", { class: "bot-grid", role: "radiogroup", "aria-label": "Shape" }, shapes);

  // colorRow: the swatches and any other color
  function colorRow(label, list, get, set) {
    const swatches = list.map((c) => el("button", { type: "button", class: "bot-swatch", style: `background:${c}`, "aria-label": `${label} ${c}`, title: c, onclick: () => { set(c); draw(); } }));
    const own = el("input", { type: "color", "aria-label": `${label}: another color`, oninput: () => { set(own.value.toLowerCase()); draw(); } });
    const other = el("label", { class: "bot-swatch bot-other", title: "Another color" }, own);
    return {
      node: el("div", { class: "field" }, el("span", { class: "label" }, label), el("div", { class: "bot-swatches", role: "group", "aria-label": label }, swatches, other)),
      draw() {
        const now = get();
        swatches.forEach((b, i) => b.setAttribute("aria-pressed", String(list[i] === now)));
        own.value = now;
        const custom = !list.includes(now);
        other.classList.toggle("on", custom);
        other.style.background = custom ? now : "";
      },
    };
  }
  const bodyRow = colorRow("Body", BODY_COLORS, () => bot.body, (c) => { bot.body = c; if (!ownEyes) bot.eyes = eyesFor(c); });
  const eyesRow = colorRow("Eyes", EYE_COLORS, () => bot.eyes, (c) => { bot.eyes = c; ownEyes = true; });

  const save = el("button", { type: "button", class: "btn primary", onclick: () => finish(botValue(bot)) }, "Save");
  const cancel = el("button", { type: "button", class: "btn ghost", onclick: () => close() }, "Cancel");
  const off = value ? el("button", { type: "button", class: "btn ghost", onclick: () => finish("") }, clear) : null;
  const box = el("div", { class: "hs-dialog bot-picker", role: "dialog", "aria-modal": "true", "aria-label": `Avatar of ${name}` },
    el("div", { class: "bot-side" }, face, el("strong", {}, name)),
    el("div", { class: "bot-main" }, el("div", { class: "field" }, el("span", { class: "label" }, "Shape"), grid), bodyRow.node, eyesRow.node),
    el("div", { class: "hs-dialog-actions" }, off, el("span", { class: "grow" }), cancel, save));
  // the class of confirmDialog's overlay: the windows under it leave Esc and the shortcuts alone
  const overlay = el("div", { class: "hs-dialog-overlay", onmousedown: (e) => { if (e.target === overlay) close(); } }, box);

  function draw() {
    face.replaceChildren(liveMark(bot, "bot-big", { place: "picker", id: "preview" }));
    shapes.forEach((b, i) => {
      const on = SHAPES[i] === bot.shape;
      b.replaceChildren(botMark({ ...bot, shape: SHAPES[i] }, "bot-cell"));
      b.setAttribute("aria-checked", String(on));
      b.tabIndex = on ? 0 : -1;
    });
    bodyRow.draw();
    eyesRow.draw();
  }

  const onKey = (e) => {
    if (e.key === "Escape") { e.preventDefault(); e.stopImmediatePropagation(); close(); return; }
    if (e.key === "Tab") {
      const all = [...box.querySelectorAll("button, input")].filter((n) => !n.disabled && n.tabIndex >= 0);
      const at = all.indexOf(document.activeElement);
      const to = e.shiftKey ? (at <= 0 ? all.length - 1 : at - 1) : at < 0 || at === all.length - 1 ? 0 : at + 1;
      e.preventDefault();
      all[to].focus();
    }
    if (!e.metaKey && !e.ctrlKey && !box.contains(e.target)) e.stopImmediatePropagation(); // no page shortcuts behind it
  };
  box.addEventListener("keydown", (e) => { if (!e.metaKey && !e.ctrlKey) e.stopPropagation(); });

  function close() {
    if (busy) return;
    window.removeEventListener("keydown", onKey, true);
    overlay.remove();
    if (before?.isConnected) before.focus({ preventScroll: true });
  }

  async function finish(v) {
    if (busy) return;
    busy = true;
    for (const b of [save, cancel, off]) if (b) b.disabled = true;
    let ok = false;
    try { await onSave(v); ok = true; } catch (err) { toast(err.message); }
    busy = false;
    for (const b of [save, cancel, off]) if (b) b.disabled = false;
    if (ok) close();
  }

  window.addEventListener("keydown", onKey, true);
  document.body.append(overlay);
  draw();
  shapes[SHAPES.indexOf(bot.shape)].focus();
}

// pickAgentAvatar: the same for an agent, saved at once; onSaved(value) after it
export function pickAgentAvatar(agent, onSaved) {
  pickAvatar({ name: agent.name, value: agent.avatar, onSave: async (avatar) => {
    await api(`/api/agents/${agent.id}/avatar`, { method: "PUT", body: { avatar } });
    agent.avatar = avatar;
    projectsChanged();
    refreshTabs(true); // the leads' tabs
    onSaved?.(avatar);
  } });
}
