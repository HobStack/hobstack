// avatar-picker.js: the window where an agent's or the assistant's avatar is chosen: the shape, the body's color, the eyes'
// color, seen as they change. The user's own shapes come from an SVG file (svg-import.js, shape-editor.js) or from a description
// (shape-draw.js). Stable theme hook: .bot-picker.
import { api } from "./api.js";
import { el, toast } from "./ui.js";
import { botMark, ownShapes, loadShapes, onShapes, claudeDraws } from "./bot.js";
import { liveMark } from "./bot-live.js";
import { SHAPES, SOFT_COLORS, BODY_COLORS, EYE_COLORS, parseBot, botValue, eyesFor, nextShape, isOwn } from "./bot-logic.js";
import { guessRoles, nameOf } from "./shape-logic.js";
import { readSvg, measure, MAX_FILE } from "./svg-import.js";
import { shapeEditor } from "./shape-editor.js";
import { drawView } from "./shape-draw.js";
import { refreshTabs } from "./project-tabs.js";
import { projectsChanged } from "./project-cache.js";

// pickAvatar: name = whose it is, value = the current one. onSave(value) saves it ("" = back to the letter / star) and may
// throw: the window then stays open. clear = the label of the button that takes the avatar off.
export function pickAvatar({ name, value, onSave, clear = "Use the letter" }) {
  const before = document.activeElement;
  const had = parseBot(value);
  const body = SOFT_COLORS[Math.floor(Math.random() * SOFT_COLORS.length)];
  const bot = had ? { ...had } : { shape: SHAPES[Math.floor(Math.random() * SHAPES.length)], body, eyes: eyesFor(body) };
  let ownEyes = !!had; // the user chose the eyes: a new body color no longer changes them
  let busy = false;
  let view = "pick"; // pick | edit (what is what) | draw (describe it)
  let editor = null, drawing = null, problem = "";

  const face = el("div", { class: "bot-preview" });

  // shapeGrid: a grid of shapes, one of which may be the chosen one; the arrows walk in it
  function shapeGrid(label) {
    const node = el("div", { class: "bot-grid", role: "radiogroup", "aria-label": label });
    let list = [], cells = [];
    const choose = (i) => { bot.shape = list[i].id; draw(); };
    return {
      node,
      set(next) {
        list = next;
        cells = list.map((x, i) => el("button", { type: "button", class: "bot-shape-btn", role: "radio", title: x.name, "aria-label": x.name, onclick: () => choose(i), onkeydown: (e) => {
          const to = nextShape(i, e.key, getComputedStyle(node).gridTemplateColumns.split(" ").length, list.length);
          if (to < 0) return;
          e.preventDefault();
          choose(to);
          cells[to].focus();
        } }));
        node.replaceChildren(...cells);
      },
      draw() {
        const at = list.findIndex((x) => x.id === bot.shape);
        cells.forEach((b, i) => {
          b.replaceChildren(botMark({ ...bot, shape: list[i].id }, "bot-cell"));
          b.setAttribute("aria-checked", String(i === at));
          b.tabIndex = i === Math.max(at, 0) ? 0 : -1;
        });
      },
      focus() { (cells.find((b) => b.getAttribute("aria-checked") === "true"))?.focus(); },
    };
  }
  const grid = shapeGrid("Shape"), mine = shapeGrid("Your shapes");
  grid.set(SHAPES.map((id) => ({ id, name: id.replace("-", " ") })));

  // ---- the user's own shapes ----
  const file = el("input", { type: "file", accept: ".svg,image/svg+xml", hidden: true });
  file.addEventListener("change", () => { const f = file.files[0]; file.value = ""; if (f) take(f); });
  const describe = el("button", { type: "button", class: "btn small", onclick: () => openDraw() }, "Describe it…");
  const change = el("button", { type: "button", class: "btn ghost small", onclick: () => { const x = chosen(); if (x) openDraw(x); } }, "Change it…");
  let sure = 0;
  const remove = el("button", { type: "button", class: "btn ghost small", onclick: async () => {
    if (!sure) { remove.textContent = "Click again to delete"; sure = setTimeout(() => { sure = 0; remove.textContent = "Delete"; }, 3000); return; }
    clearTimeout(sure);
    sure = 0;
    remove.textContent = "Delete";
    const id = bot.shape;
    try {
      await api(`/api/avatar-shapes/${id}`, { method: "DELETE" });
      bot.shape = SHAPES[0];
      await loadShapes(true);
    } catch (err) { toast(err.message); }
  } }, "Delete");
  const chosen = () => ownShapes().find((x) => x.id === bot.shape);
  const mineBox = el("div", { class: "field" }, el("span", { class: "label" }, "Your shapes"), mine.node,
    el("div", { class: "bot-row" }, el("button", { type: "button", class: "btn small", onclick: () => file.click() }, "Upload SVG…"), describe, file, change, remove));

  async function take(f) {
    try {
      if (f.size > MAX_FILE) throw new Error("The SVG is over 1 MB. Simplify it first.");
      const got = readSvg(await f.text());
      openEditor({ name: nameOf(f.name), parts: guessRoles(got.parts, got.view), say: got.skipped.length ? `Not taken from the file: ${got.skipped.join(", ")}.` : "" });
    } catch (err) { toast(err.message); }
  }

  function openEditor(raw) {
    view = "edit";
    editor = shapeEditor({ ...raw, colors: () => bot, onChange: (shape, why) => { problem = why; draw(); } });
    place();
    editor.start();
    editor.focus();
  }

  function openDraw(from = null) {
    drawing?.destroy();
    view = "draw";
    drawing = drawView({ from, onTake: (v) => {
      bot.body = v.body;
      bot.eyes = v.eyes;
      ownEyes = true;
      openEditor({ name: v.name, parts: measure(v.parts.map((p) => ({ ...p, m: p.m?.length === 6 ? p.m : [1, 0, 0, 1, 0, 0] }))) });
    } });
    place();
    drawing.focus();
  }

  function back() {
    if (view === "edit" && drawing) { view = "draw"; editor = null; place(); drawing.focus(); return; }
    drawing?.destroy();
    drawing = editor = null;
    view = "pick";
    place();
    (isOwn(bot.shape) ? mine : grid).focus();
  }

  async function addShape() {
    if (busy) return;
    busy = true;
    draw();
    try {
      const saved = await api("/api/avatar-shapes", { method: "POST", body: editor.shape() });
      bot.shape = saved.id;
      await loadShapes(true);
      busy = false;
      drawing?.destroy();
      drawing = null;
      back();
    } catch (err) { toast(err.message); }
    busy = false;
    draw();
  }

  // colorRow: the swatches and any other color; first = the recommended ones, in a row of their own above
  function colorRow(label, colors, get, set, first = []) {
    const list = [...first, ...colors];
    const swatches = list.map((c) => el("button", { type: "button", class: "bot-swatch", style: `background:${c}`, "aria-label": `${label} ${c}`, title: c, onclick: () => { set(c); draw(); } }));
    const own = el("input", { type: "color", "aria-label": `${label}: another color`, oninput: () => { set(own.value.toLowerCase()); draw(); } });
    const other = el("label", { class: "bot-swatch bot-other", title: "Another color" }, own);
    return {
      node: el("div", { class: "field" }, el("span", { class: "label" }, label), first.length ? [el("span", { class: "bot-swatches-name" }, "Recommended"),
          el("div", { class: "bot-swatches", role: "group", "aria-label": `${label}: recommended` }, swatches.slice(0, first.length)),
          el("span", { class: "bot-swatches-name" }, "Vivid")] : null,
        el("div", { class: "bot-swatches", role: "group", "aria-label": label }, swatches.slice(first.length), other)),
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
  const bodyRow = colorRow("Body", BODY_COLORS, () => bot.body, (c) => { bot.body = c; if (!ownEyes) bot.eyes = eyesFor(c); }, SOFT_COLORS);
  const eyesRow = colorRow("Eyes", EYE_COLORS, () => bot.eyes, (c) => { bot.eyes = c; ownEyes = true; });

  const save = el("button", { type: "button", class: "btn primary", onclick: () => finish(botValue(bot)) }, "Save");
  const cancel = el("button", { type: "button", class: "btn ghost", onclick: () => close() }, "Cancel");
  const off = value ? el("button", { type: "button", class: "btn ghost", onclick: () => finish("") }, clear) : null;
  const backBtn = el("button", { type: "button", class: "btn ghost", onclick: () => back() }, "Back");
  const add = el("button", { type: "button", class: "btn primary", onclick: () => addShape() }, "Use this shape");
  const main = el("div", { class: "bot-main" }), actions = el("div", { class: "hs-dialog-actions" });
  const box = el("div", { class: "hs-dialog bot-picker", role: "dialog", "aria-modal": "true", "aria-label": `Avatar of ${name}` },
    el("div", { class: "bot-side" }, face, el("strong", {}, name)), main, actions);
  // the class of confirmDialog's overlay: the windows under it leave Esc and the shortcuts alone
  const overlay = el("div", { class: "hs-dialog-overlay", onmousedown: (e) => { if (e.target === overlay && view === "pick") close(); } }, box);
  // an SVG dropped on the window
  box.addEventListener("dragover", (e) => { if (e.dataTransfer?.types.includes("Files")) { e.preventDefault(); e.stopPropagation(); } });
  box.addEventListener("drop", (e) => { const f = e.dataTransfer?.files[0]; if (!f) return; e.preventDefault(); e.stopPropagation(); take(f); });

  // place: what the window holds in this view
  function place() {
    const grow = el("span", { class: "grow" });
    if (view === "pick") {
      main.replaceChildren(el("div", { class: "field" }, el("span", { class: "label" }, "Shape"), grid.node), mineBox, bodyRow.node, eyesRow.node);
      actions.replaceChildren(...[off, grow, cancel, save].filter(Boolean));
    } else if (view === "edit") {
      main.replaceChildren(editor.node, bodyRow.node, eyesRow.node);
      actions.replaceChildren(backBtn, grow, add);
    } else {
      main.replaceChildren(drawing.node);
      actions.replaceChildren(backBtn, grow);
    }
    draw();
  }

  function draw() {
    face.replaceChildren(liveMark(view === "edit" ? { ...bot, shape: "edit" } : bot, "bot-big", { place: "picker", id: "preview" }));
    grid.draw();
    mine.draw();
    describe.hidden = !claudeDraws();
    change.hidden = !claudeDraws() || !chosen();
    remove.hidden = !chosen();
    add.disabled = busy || !!problem;
    add.title = problem;
    editor?.draw();
    bodyRow.draw();
    eyesRow.draw();
  }
  const setMine = () => { mine.set(ownShapes()); mine.node.hidden = !ownShapes().length; draw(); };

  const onKey = (e) => {
    if (e.key === "Escape") { e.preventDefault(); e.stopImmediatePropagation(); if (view === "pick") close(); else back(); return; }
    if (e.key === "Tab") {
      const all = [...box.querySelectorAll("button, input, textarea, .bot-part")].filter((n) => !n.disabled && n.tabIndex >= 0 && n.getClientRects().length);
      const at = all.indexOf(document.activeElement);
      const to = e.shiftKey ? (at <= 0 ? all.length - 1 : at - 1) : at < 0 || at === all.length - 1 ? 0 : at + 1;
      e.preventDefault();
      all[to]?.focus();
    }
    if (!e.metaKey && !e.ctrlKey && !box.contains(e.target)) e.stopImmediatePropagation(); // no page shortcuts behind it
  };
  box.addEventListener("keydown", (e) => { if (!e.metaKey && !e.ctrlKey) e.stopPropagation(); });

  function close() {
    if (busy) return;
    drawing?.destroy();
    stopShapes();
    clearTimeout(sure);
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
  const stopShapes = onShapes(setMine);
  place();
  setMine();
  loadShapes();
  (isOwn(bot.shape) ? mine : grid).focus();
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
