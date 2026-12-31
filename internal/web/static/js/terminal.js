// terminal.js: the terminal panel above the project's status bar: the user's own shell in a project folder, one tab per
// shell. The shells live in the server (internal/term), so they keep running while the user is on another page or tab;
// this page draws them with xterm.js (vendor/xterm, loaded on the first open) over a WebSocket (internal/web/api_term.go).
// Only in the app's own window: it gives the page a key that the server asks for (an agent's curl does not have it).
import { api } from "./api.js";
import { el, toast } from "./ui.js";
import { confirmDialog } from "./dialog.js";
import { devIcon } from "./devbar.js";
import { EMBEDDED } from "./embed.js";

// taken at load, before any mod runs, and removed from the global: only this module has it. "" = in a browser, no terminal
const APP_KEY = window.hobstackApp?.terminalKey || "";
if (window.hobstackApp) delete window.hobstackApp.terminalKey;

// call: a request to the terminal routes, with the key
const call = (path, opts = {}) => api(path, { ...opts, headers: { "X-HobStack-Terminal": APP_KEY } });

const HEIGHT_KEY = "hobstack-term-height";
const OPEN_KEY = (pid) => `hobstack-term-open-${pid}`; // the shown terminal's id while the panel is open
const MIN_H = 120;

function read(key) { try { return localStorage.getItem(key); } catch { return null; } }
function save(key, v) {
  try { if (v == null) localStorage.removeItem(key); else localStorage.setItem(key, v); } catch { /* not remembered */ }
}

// xterm.js, once per page load
let lib = null;
function loadXterm() {
  lib ||= (async () => {
    const css = el("link", { rel: "stylesheet", href: "vendor/xterm/xterm.css" });
    document.head.append(css);
    const [{ Terminal }, { FitAddon }] = await Promise.all([
      import("../vendor/xterm/xterm.mjs"), import("../vendor/xterm/addon-fit.mjs"),
      new Promise((ok) => { css.onload = css.onerror = ok; }),
      // the cell's width is measured once: the font has to be there
      document.fonts?.load('13px "JetBrains Mono"').catch(() => {}),
    ]);
    return { Terminal, FitAddon };
  })().catch((err) => { lib = null; throw err; });
  return lib;
}

// themeColors: the terminal's colors from the app's theme (the CSS variables, resolved by the browser)
function themeColors() {
  const probe = el("span", { hidden: true });
  document.body.append(probe);
  const c = (name) => { probe.style.color = `var(--${name})`; return getComputedStyle(probe).color; };
  const t = {
    background: c("deep"), foreground: c("text"), cursor: c("teal"), cursorAccent: c("deep"), selectionBackground: c("line-2"),
    black: c("line-2"), red: c("red"), green: c("green"), yellow: c("amber"), blue: c("blue"), magenta: c("purple"), cyan: c("teal"), white: c("soft"),
    brightBlack: c("muted"), brightRed: c("red"), brightGreen: c("green"), brightYellow: c("amber"), brightBlue: c("blue"),
    brightMagenta: c("purple"), brightCyan: c("teal"), brightWhite: c("text"),
  };
  probe.remove();
  return t;
}

const isToggle = (e) => e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey && e.code === "Backquote";

// mountTerminal: { panel, button, destroy }. folders() = the project's folders [{id, name}].
export function mountTerminal({ projectId, folders }) {
  const base = `/api/projects/${projectId}/terminals`;
  const button = el("button", { type: "button", class: "devbar-chip term-toggle", title: "Terminal (Ctrl+`)", hidden: true,
    onclick: () => toggle() }, el("span", { class: "term-prompt", "aria-hidden": "true" }, ">_"), "Terminal");
  const tabs = el("div", { class: "term-tabs", role: "tablist", "aria-label": "Terminals" });
  const add = el("button", { type: "button", class: "term-btn", title: "New terminal", "aria-label": "New terminal", onclick: () => addClicked() }, "+");
  const menu = el("div", { class: "term-menu", hidden: true });
  const hide = el("button", { type: "button", class: "term-btn", title: "Hide (the terminals keep running)", "aria-label": "Hide the terminal panel",
    onclick: () => close() }, devIcon("chevron"));
  const grip = el("div", { class: "term-grip", role: "separator", "aria-orientation": "horizontal", "aria-label": "Terminal height" });
  const screens = el("div", { class: "term-screens" });
  const panel = el("section", { class: "term-panel", "aria-label": "Terminal", hidden: true },
    grip, el("div", { class: "term-head" }, tabs, el("div", { class: "term-add" }, add, menu), el("span", { class: "grow" }), hide), screens);

  let views = [];     // the open terminals: { id, folderId, node, term, fit, ws }
  let current = null;
  let gone = false;
  let opening = false;
  let windowsBuild = 0;

  // ---------- one terminal ----------
  // fresh: just started here, so the replay is its first output and the questions in it (e.g. "where is the cursor?")
  // get an answer; on a later attach they were answered long ago, and a second answer would be typed into the shell
  async function addView(info, fresh) {
    const { Terminal, FitAddon } = await loadXterm();
    if (gone) return null;
    const node = el("div", { class: "term-screen", hidden: true });
    screens.append(node);
    const term = new Terminal({ fontFamily: getComputedStyle(document.documentElement).getPropertyValue("--mono").trim() || "monospace",
      fontSize: 13, lineHeight: 1.2, scrollback: 5000, cursorBlink: true, macOptionIsMeta: false, minimumContrastRatio: 4.5, theme: themeColors(),
      windowsPty: windowsBuild ? { backend: "conpty", buildNumber: windowsBuild } : undefined });
    const fit = new FitAddon();
    term.loadAddon(fit);
    const v = { id: info.id, folderId: info.folderId, node, term, fit, ws: null, answers: fresh, tries: 0 };
    views.push(v);
    term.attachCustomKeyEventHandler((e) => !isToggle(e)); // the shortcut reaches the page
    const encoder = new TextEncoder();
    const sendKeys = (bytes) => { if (v.answers && v.ws?.readyState === WebSocket.OPEN) v.ws.send(bytes); };
    term.onData((d) => sendKeys(encoder.encode(d)));
    term.onBinary((d) => sendKeys(Uint8Array.from(d, (ch) => ch.charCodeAt(0))));
    term.onResize(() => sendSize(v));
    return v;
  }

  function sendSize(v) {
    if (v.ws?.readyState === WebSocket.OPEN) v.ws.send(JSON.stringify({ cols: v.term.cols, rows: v.term.rows }));
  }

  function connect(v) {
    const ws = new WebSocket(`ws://${location.host}${base}/${v.id}/ws`, ["hobstack-terminal", APP_KEY]);
    ws.binaryType = "arraybuffer";
    v.ws = ws;
    let first = true;
    ws.onopen = () => sendSize(v);
    ws.onmessage = (e) => {
      const bytes = new Uint8Array(e.data);
      if (!first) { v.term.write(bytes); return; }
      first = false;
      v.tries = 0;
      v.term.write(bytes, () => { v.answers = true; });
    };
    ws.onclose = async (e) => {
      if (gone || v.ws !== ws) return;
      if (e.code === 1000) { drop(v); return; } // the shell ended
      // the connection was lost (HobStack restarted, the computer slept): attach again while the shell still exists
      if (++v.tries > 5) { v.term.write("\r\n\x1b[31m[disconnected]\x1b[0m\r\n"); return; }
      await new Promise((ok) => setTimeout(ok, 400 * v.tries));
      if (gone || !views.includes(v)) return;
      const list = await call(base).catch(() => null);
      if (gone || !views.includes(v)) return;
      if (list && !list.terminals.some((t) => t.id === v.id)) { drop(v); return; }
      v.answers = false;
      v.term.reset();
      connect(v);
    };
  }

  function drop(v) {
    const i = views.indexOf(v);
    if (i < 0) return;
    const hadFocus = v.node.contains(document.activeElement);
    views.splice(i, 1);
    const ws = v.ws;
    v.ws = null;
    ws?.close();
    v.term.dispose();
    v.node.remove();
    if (current === v) {
      current = null;
      const next = views[Math.min(i, views.length - 1)];
      if (next) show(next, hadFocus); else close();
    }
    drawTabs();
  }

  function show(v, focus = true) {
    current = v;
    for (const x of views) x.node.hidden = x !== v;
    drawTabs();
    save(OPEN_KEY(projectId), v.id);
    if (!v.term.element) v.term.open(v.node); // opened only when visible: the size is measured here
    v.fit.fit();
    if (!v.ws) connect(v);
    if (focus) v.term.focus();
  }

  // ---------- the tabs ----------
  const folderName = (id) => folders().find((f) => f.id === id)?.name || "Terminal";
  function drawTabs() {
    const seen = {};
    tabs.replaceChildren(...views.map((v) => {
      const n = (seen[v.folderId] = (seen[v.folderId] || 0) + 1);
      const name = folderName(v.folderId) + (n > 1 ? ` ${n}` : "");
      return el("div", { class: "term-tab" + (v === current ? " on" : "") },
        el("button", { type: "button", role: "tab", class: "term-tab-name", "aria-selected": String(v === current), onclick: () => show(v) }, name),
        el("button", { type: "button", class: "term-tab-x", title: "Close", "aria-label": `Close ${name}`, onclick: () => end(v, name) }, "×"));
    }));
  }

  async function end(v, name) {
    try {
      const { terminals } = await call(base);
      const info = terminals.find((t) => t.id === v.id);
      if (info?.busy && !(await confirmDialog(`A command is still running in ${name}. Close the terminal and stop it?`, { ok: "Close", danger: true }))) return;
      if (info) await call(`${base}/${v.id}`, { method: "DELETE" });
    } catch (err) {
      if (err.status !== 404) { toast(err.message); return; }
    }
    drop(v);
  }

  function addClicked() {
    const list = folders();
    if (list.length < 2) { create(list[0]?.id); return; }
    if (!menu.hidden) { menu.hidden = true; return; }
    menu.replaceChildren(...list.map((f) => el("button", { type: "button", onclick: () => { menu.hidden = true; create(f.id); } }, f.name)));
    menu.hidden = false;
    menu.firstChild.focus();
  }

  async function create(folderId) {
    if (opening) return;
    opening = true;
    try {
      await loadXterm();
      const info = await call(base, { method: "POST", body: { folderId, cols: current?.term.cols || 80, rows: current?.term.rows || 24 } });
      const v = await addView(info, true);
      if (v) show(v);
    } catch (err) {
      toast(err.message);
    } finally { opening = false; }
  }

  // ---------- the panel ----------
  function setHeight(h) {
    const max = Math.max(MIN_H, window.innerHeight * 0.75);
    const px = `${Math.round(Math.min(max, Math.max(MIN_H, h)))}px`;
    panel.style.height = px;
    document.documentElement.style.setProperty("--term-h", px); // the Ask Kai button moves above (terminal.css)
  }

  async function open(wanted, focus = true) {
    panel.hidden = false;
    button.classList.add("open");
    setHeight(Number(read(HEIGHT_KEY)) || 280);
    if (current) { show(current, focus); return; }
    try {
      const { terminals } = await call(base);
      for (const t of terminals) if (!views.some((v) => v.id === t.id)) await addView(t, false);
    } catch (err) { toast(err.message); }
    if (gone || panel.hidden) return;
    const v = views.find((x) => x.id === wanted) || views[0];
    if (v) show(v, focus);
    else if (focus) await create(folders()[0]?.id);
    else close(); // back on the page, but its shells ended meanwhile
  }

  function close() {
    panel.hidden = true;
    menu.hidden = true;
    button.classList.remove("open");
    save(OPEN_KEY(projectId), null);
  }
  const toggle = () => (panel.hidden ? open() : close());

  grip.addEventListener("pointerdown", (e) => {
    e.preventDefault();
    grip.setPointerCapture(e.pointerId);
    const from = e.clientY + panel.offsetHeight;
    const move = (ev) => setHeight(from - ev.clientY);
    const up = () => {
      grip.removeEventListener("pointermove", move);
      save(HEIGHT_KEY, String(panel.offsetHeight));
    };
    grip.addEventListener("pointermove", move);
    grip.addEventListener("lostpointercapture", up, { once: true });
  });

  const sizes = new ResizeObserver(() => { if (current && !panel.hidden) current.fit.fit(); });
  sizes.observe(screens);
  // the theme changed: its stylesheet may still load, so the colors are read a bit later
  let themeT = 0;
  const themes = new MutationObserver(() => {
    clearTimeout(themeT);
    themeT = setTimeout(() => { const t = themeColors(); for (const v of views) v.term.options.theme = t; }, 300);
  });
  themes.observe(document.documentElement, { attributes: true });
  const onKey = (e) => { if (isToggle(e) && !button.hidden) { e.preventDefault(); toggle(); } };
  const onDown = (e) => { if (!menu.hidden && !menu.parentNode.contains(e.target)) menu.hidden = true; };
  document.addEventListener("keydown", onKey);
  document.addEventListener("pointerdown", onDown, true);

  // init: once the project is known. Not inside another machine's frame, nor where the server has no terminal.
  if (APP_KEY && !EMBEDDED) call(base).then((r) => {
    if (gone || !r.supported) return;
    windowsBuild = r.windowsBuild;
    button.hidden = false;
    const was = read(OPEN_KEY(projectId));
    if (was) open(was, false);
  }).catch(() => { /* no button */ });

  return {
    panel, button,
    refresh: drawTabs, // the folders' names came or changed
    destroy() {
      gone = true;
      clearTimeout(themeT);
      sizes.disconnect();
      themes.disconnect();
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("pointerdown", onDown, true);
      for (const v of views) { v.ws?.close(); v.term.dispose(); } // the shells stay in the server
      views = [];
    },
  };
}
