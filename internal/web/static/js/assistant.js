import { openForWork } from "./project-tabs.js";
import { choicesNode } from "./reply-choices.js";
import { setKaiOpen, viewingChanged } from "./viewing.js";
import { api, upload } from "./api.js";
import { onPasteFiles, dropZone, pendingFiles, releaseThumb } from "./paste.js";
import { growField } from "./grow-field.js";
import { openImage } from "./image-viewer.js";
import { el, svg, toast } from "./ui.js";
import { renderMarkdown, userText } from "./md.js";
import { pathLinker } from "./paths.js";
import { cachedProjects, loadProjects, projectsStale } from "./project-cache.js";
import { attachProjectMentions, attachSkills } from "./mentions.js";
import { sentence } from "./live.js";
import { doingText } from "./live-logic.js";
import { pageContext, splitRoutes, isRoute, batchStatus, batchActions, clipValue, isSuggestion, openSuggestions, chatShows, madeFor } from "./assistant-logic.js";
import { openFeedback } from "./feedback.js";
import { setBotState } from "./bot-live.js";
import { assistantState } from "./bot-motion.js";
import { keepAtEnd } from "./chat-end.js";
import { chatPager, watchTop } from "./chat-pages.js";
import { personaName, personaMark, setPersona, onPersona } from "./persona.js";

// assistant.js: Kai, HobStack's own assistant (spec docs/superpowers/specs/2026-12-16-hobstack-assistant-design.md).
// The ✦ button at the bottom right of every page (.hs-assistant-button) opens a floating chat panel
// (.hs-assistant-panel); ⌘K's "Ask Kai" row opens it with the question already sent (openAssistant).
// Kai's page (#/kai, kai.js) shows the same chat: attachChat moves the chat's elements there and back, so a draft, a typed key
// and the cards are never lost.
// The answers come through the app-level stream (/api/events, type "assistant": message / status / batch / navigate /
// bug_report); app.js routes them to assistantEvent. A change Kai makes is a card in the chat (a "batch" row): Apply /
// Drop while it waits for the user, Undo once applied (internal/assistant/changes.go). Both class names are part of the themes' stable contract.

const STORE_KEY = "hobstack-assistant"; // {open, expanded}
const CLIENT_KEY = "hobstack-client-id"; // this tab's id: open_page / draft_bug_report act only in the tab that asked

// MODES: the three ways the assistant may act; the texts are the spec's, shared with Assistant settings
export const MODES = [
  ["ask", "Ask me every time", "Every change is proposed first; nothing changes until you Apply."],
  ["mixed", "Mixed", "What you ask for happens directly; what I think of myself is proposed first."],
  ["direct", "Direct", "What you ask happens directly."],
];
// MODES_NOW: the line under the modes (first-use card): what Kai can change, and what always asks
export const MODES_NOW = "I can change projects' settings, agents, columns, recurring tasks, folders, Library items (and add new " +
  "MCP servers and skills), create projects, work on tasks, write to agents, answer their questions and start / stop teams. Full autonomy, new " +
  "or turned-on Library items, folders and creating or deleting a project always wait for your Apply; keys, Claude accounts and " +
  "what agents ask permission for stay with you.";
export const modeLabel = (m) => MODES.find(([k]) => k === m)?.[1] || "Mode not chosen";

const s = {
  mounted: false,
  available: false, // GET /api/assistant answered: the button, the panel and ⌘K's ask row exist
  status: { working: false, error: "", mode: "" },
  prefs: {},
  files: [],         // attached to the next message
  about: null,       // the suggestion the next message replies to
  sending: false,
  pager: null,       // the older messages (chat-pages.js)
  messages: [],      // the visible conversation, oldest first
  batches: new Map(), // change cards by id (the "batch" rows), as the server last sent them
  keyDrafts: new Map(), // batch id -> {key name: typed value}, only in this page, for the MCP keys on a card
  ids: new Set(),    // message ids already drawn (the POST answer and the stream both bring a user row)
  local: [],         // rows shown only in this tab (pages opened), never saved
  ui: null,          // the DOM (built once)
  page: null,        // on Kai's page: {onChange, show}; the chat is there and the button and the panel hide
};

// clientId: a random id for this browser tab, kept for the tab's life (sessionStorage)
export function clientId() {
  let id = "";
  try { id = sessionStorage.getItem(CLIENT_KEY) || ""; } catch { /* storage off: a new id per page load */ }
  if (!id) {
    id = Math.random().toString(36).slice(2, 10) + Date.now().toString(36);
    try { sessionStorage.setItem(CLIENT_KEY, id); } catch { /* see above */ }
  }
  return id;
}

function readState() {
  try { return JSON.parse(localStorage.getItem(STORE_KEY) || "{}") || {}; } catch { return {}; }
}
function saveState(patch) {
  const next = { ...readState(), ...patch };
  try { localStorage.setItem(STORE_KEY, JSON.stringify(next)); } catch { /* not kept */ }
}

// assistantAvailable: the ⌘K field shows "Ask Kai" only when the assistant answered
export function assistantAvailable() { return s.available; }

// currentPage: what the assistant is told about the page (assistant.Page), from the address and the open things on it
function currentPage() {
  const hash = location.hash || "#/";
  const pid = Number(/^#\/(?:kai\/)?p\/(\d+)/.exec(hash)?.[1]) || 0;
  const project = pid ? (cachedProjects() || []).find((p) => p.id === pid) || null : null;
  const text = (sel) => document.querySelector(sel)?.textContent?.trim() || "";
  const taskRef = text(".modal-overlay .modal-head-main .task-id");
  const agentName = text(".lead-page:not([hidden]) .member-name") || text(".console:not([hidden]) .agent-pick-name");
  const itemName = text(".lib-item-title");
  return {
    ...pageContext(hash, {
      project, task: taskRef ? { ref: taskRef } : null, agent: agentName ? { name: agentName } : null,
      item: itemName ? { name: itemName } : null,
    }),
    clientId: clientId(),
  };
}

// mountAssistant: once, after the first page (app.js). Without the assistant (503) nothing is drawn.
// A second call waits for the first.
let mounting = null;
export function mountAssistant() {
  mounting ||= (async () => {
    await load();
    s.mounted = true;
    if (!s.available) return;
    build();
    if (readState().open) setOpen(true, { focus: false });
    render();
  })();
  return mounting;
}

// attachChat: Kai's page takes the chat: its body goes into host, the mode chip and the context ring into tools. onChange
// gets the status and whether there are messages, now and at every redraw; show brings the chat in front (a narrow window
// may show the work), showWork the work; isClosed = the page closed while this waited. -> detach(), which gives everything back to the panel,
// open or closed as it was. null = the assistant is not available, or the page closed.
export async function attachChat(host, tools, { onChange, show, showWork, isClosed }) {
  await mountAssistant();
  if (!s.available) await refreshAssistant(); // it may have come back since the first page
  if (!s.available || !s.ui || isClosed()) return null;
  const { panel, body, chip, ctx } = s.ui;
  const mine = { onChange, show, showWork };
  s.page = mine;
  viewingChanged();
  panel.hidden = true;
  host.append(body);
  tools.append(chip, ctx);
  render();
  grow();
  scrollDown();
  return () => {
    if (s.page !== mine) return; // another page view took it meanwhile
    s.page = null;
    viewingChanged();
    panel.append(body);
    s.ui.tools.append(chip, ctx);
    if (readState().open) setOpen(true, { focus: false });
    render();
    grow();
    scrollDown();
  };
}

// focusChat: the message field, on Kai's page
export function focusChat() { s.ui?.input.focus({ preventScroll: true }); }

// load: GET /api/assistant into the state; false when the assistant is not there
async function load() {
  let d;
  try { d = await api("/api/assistant"); } catch { s.available = false; return false; }
  s.available = true;
  s.status = d.status || s.status;
  s.prefs = d.prefs || {};
  setPersona(s.prefs);
  s.spend = d.spend || {};
  setMessages(d);
  // the open suggestions, whatever page of the chat they came in; one decided meanwhile is no longer among them
  for (const b of openSuggestions(s.batches.values())) s.batches.delete(b.id);
  for (const b of d.suggestions || []) s.batches.set(b.id, b);
  drawSuggestions();
  setFollows(d.follows);
  return true;
}

// setMessages: the last messages; the older ones already here stay when the two meet (the same chat, read again)
function setMessages(d) {
  const list = d.messages || [], first = list[0]?.id;
  const meet = first && s.ids.has(first);
  const older = meet ? s.messages.filter((m) => m.id && m.id < first) : [];
  s.messages = older.concat(list);
  s.ids = new Set(s.messages.map((m) => m.id));
  s.batches = new Map([...(meet ? s.batches : []), ...(d.batches || []).map((b) => [b.id, b])]);
  if (older.length && s.pager) return; // it goes on from where it was
  s.pager?.close();
  s.pager = chatPager({
    fetch: async (before) => {
      const p = await api(`/api/assistant/messages?before=${before}`);
      for (const b of p.batches || []) if (!s.batches.has(b.id)) s.batches.set(b.id, b);
      return { messages: p.messages || [], more: p.more };
    },
    show: (old) => {
      for (const m of old) s.ids.add(m.id);
      s.messages = old.concat(s.messages);
      if (!s.ui) return;
      s.ui.end.prepend(render);
      s.ui.checkTop();
    },
  });
  s.pager.start({ messages: list, more: d.more });
}

// refreshAssistant: Assistant settings changed something (mode, button, new chat): read it again and redraw
export async function refreshAssistant() {
  if (!s.mounted) { await mountAssistant(); return; }
  const was = s.available;
  await load();
  if (s.available && !s.ui) build();
  if (s.ui) render();
  if (!was && s.available) placeButton();
}

// assistantResync: the app stream came back after a gap: events may have been lost
export function assistantResync() { if (s.mounted) refreshAssistant(); }

// onFollows: f gets what the assistant follows, now and at every change (Kai's page). -> stop()
const followers = new Set();
let follows = [];
export function onFollows(f) { followers.add(f); f(follows); return () => followers.delete(f); }
// onSuggestions: f gets the suggestions that wait for the user, now and at every change (Kai's page). -> stop()
const ideaWatchers = new Set();
let ideas = [], ideasKey = "[]";
export function onSuggestions(f) { ideaWatchers.add(f); f(ideas); return () => ideaWatchers.delete(f); }
function drawSuggestions() {
  const list = openSuggestions(s.batches.values()), key = JSON.stringify(list);
  if (key === ideasKey) return;
  [ideas, ideasKey] = [list, key];
  for (const f of ideaWatchers) f(ideas);
}
const GIVES_WORK = ["create_task", "message_agent", "start_team", "resume_task", "answer_question"]; // its changes that set a team to work
function setFollows(list) { follows = list || []; openForWork(follows.map((f) => ({ projectId: f.projectId, agentId: f.agentId, follow: f.id, machineId: f.machineId }))); for (const f of followers) f(follows); }

// openAssistant: open the panel; with a text, send it as a message (⌘K's ask row)
export async function openAssistant(text) {
  await mountAssistant();
  if (!s.available) { toast("The assistant is not available"); return; }
  if (s.page) { s.page.show(); if (!text) focusChat(); } else setOpen(true, { focus: !text });
  if (text && text.trim()) await send(text.trim());
}

// assistantEvent: the "assistant" events of the app stream ({kind, data})
export function assistantEvent(ev) {
  if (!s.ui || !ev) return;
  const d = ev.data || {};
  if (ev.kind === "message") {
    if (d.id && s.ids.has(d.id)) return;
    if (d.id) s.ids.add(d.id);
    s.messages.push(d);
    if (d.role !== "user" && d.role !== "aside") s.status = { ...s.status, unread: !(isOpen() && document.hasFocus()) }; // the server says when it was read (viewing.js)
    render();
    if (d.runId === "reminder" && !isOpen()) toast(d.text, "ok", { label: "Show", onClick: () => { location.hash = "#/kai"; } }, 30_000);
  } else if (ev.kind === "batch") {
    // a change card was made or decided (here or in another tab)
    const was = s.batches.get(d.id)?.status;
    if (d.id) s.batches.set(d.id, d);
    if (d.status === "applied" && was !== "applied" && GIVES_WORK.includes(d.tool)) openForWork([{ projectId: d.projectId }]);
    render();
  } else if (ev.kind === "facts") {
    window.dispatchEvent(new Event("hobstack-facts")); // facts-settings.js
  } else if (ev.kind === "library") {
    window.dispatchEvent(new Event("hobstack-own-tools")); // own-tools.js
  } else if (ev.kind === "follows") {
    setFollows(ev.data);
  } else if (ev.kind === "status") {
    s.status = { ...s.status, ...d };
    render();
  } else if (ev.kind === "settings") {
    // Assistant settings changed (maybe in another tab): the mode chip, the first-use card, the floating button
    s.prefs = d;
    setPersona(d);
    s.status = { ...s.status, mode: d.mode || "" };
    render();
  } else if (ev.kind === "navigate") {
    // only the tab that asked moves; another open tab (or a closed one) ignores it
    if (!d.route || d.clientId !== clientId()) return;
    location.hash = d.route;
    s.local.push({ kind: "opened", route: d.route, after: lastId() });
    render();
  } else if (ev.kind === "bug_report") {
    if (d.clientId !== clientId()) return;
    openFeedback(null, { kind: "bug", prefill: { title: d.title || "", body: d.body || "" }, includeLog: d.includeLog !== false });
  }
}

const lastId = () => (s.messages.length ? s.messages[s.messages.length - 1].id || 0 : 0);
const isOpen = () => !!s.ui && (!!s.page || !s.ui.panel.hidden);
setKaiOpen(isOpen); // no system notification about its report while the user reads it here

// ---------- the DOM ----------

function build() {
  const input = el("textarea", { class: "hsa-input", rows: 1, maxlength: 8000 });
  const sendBtn = el("button", { type: "button", class: "btn small primary hsa-send", onclick: () => submit() }, "Send");
  const picker = el("input", { type: "file", multiple: true, hidden: true, onchange: () => { addFiles(picker.files); picker.value = ""; } });
  const clip = el("button", { type: "button", class: "clip", "aria-label": "Attach files", title: "Attach files", onclick: () => picker.click() }, "\u{1F4CE}");
  const chips = el("div", { class: "chips" });
  const stopBtn = el("button", { type: "button", class: "btn small hsa-stop", onclick: stop }, "Stop");
  const list = el("div", { class: "hsa-list", role: "log", "aria-live": "polite" });
  // its bubble while it writes: the last row of the list, always the same node, so the dots go on across redraws
  const doing = el("span", { class: "hsa-doing" }); // beside them, what it does now, in words
  const typing = el("div", { class: "hsa-msg hsa-answer hsa-typing", "aria-hidden": "true" },
    el("div", { class: "hsa-bubble" }, el("span", { class: "typing-dots" }, el("i"), el("i"), el("i")), doing));
  const working = el("div", { class: "hsa-said", role: "status" }); // the same for a screen reader
  const modeCard = el("div", { class: "hsa-modes", hidden: true });
  const ctx = el("span", { class: "hsa-context" });
  const chip = el("button", { type: "button", class: "hsa-chip", title: "How freely it acts · Assistant settings",
    onclick: () => { location.hash = "#/kai/settings/behavior"; } });
  const menu = el("details", { class: "hsa-menu" },
    el("summary", { class: "hsa-icon-btn", "aria-label": "More", title: "More" }, "⋯"),
    el("div", { class: "hsa-menu-panel" },
      el("button", { type: "button", onclick: () => { menu.open = false; newChat(); } }, "New chat"),
      el("button", { type: "button", onclick: () => { menu.open = false; location.hash = "#/kai/settings"; } }, "Settings")));
  const tools = el("div", { class: "hsa-tools" }, chip, ctx);
  const about = el("div", { class: "reply-bar", hidden: true });
  const compose = el("div", { class: "hsa-compose" }, about, chips, clip, picker, input, stopBtn, sendBtn);
  // where no work column shows them (the panel, the desktop window, a narrow page): how many wait, and the way there
  const ideasLink = el("a", { class: "hsa-ideas", href: "#/kai", hidden: true, onclick: (e) => { if (s.page?.showWork) { e.preventDefault(); s.page.showWork(); } } });
  const body = el("div", { class: "hsa-body" }, list, working, modeCard, ideasLink, compose);
  // @ names a project: the list in memory at once, a fresh one for the next key
  attachProjectMentions(input, compose, async () => {
    const fresh = projectsStale() ? loadProjects() : null;
    fresh?.catch(() => {});
    return cachedProjects() || await fresh;
  });
  // "/" at the start calls a skill: the assistant's own first, then the Library's others, which picking turns on for it
  let skills = null;
  attachSkills(input, compose, async () => {
    if (!skills || Date.now() - skills.at > 30000) {
      const all = (await api("/api/assistant/library")).filter((s) => s.kind === "skill");
      skills = { at: Date.now(), list: [...all.filter((s) => s.on), ...all.filter((s) => !s.on).map((s) => ({ ...s, note: "off" }))] };
    }
    return skills.list;
  }, {
    none: "No skills in the Library yet",
    onPick: (s) => {
      if (s.on) return;
      skills = null;
      turningOn = api(`/api/assistant/library/${s.id}`, { method: "PUT", body: { on: true } }).catch((err) => toast(err.message));
    },
  });
  onPasteFiles(input, addFiles);
  dropZone(body, addFiles);
  const expandBtn = el("button", { type: "button", class: "hsa-icon-btn", onclick: () => setExpanded(!panel.classList.contains("expanded")) });
  const minBtn = el("button", { type: "button", class: "hsa-icon-btn", "aria-label": "Minimize", title: "Minimize",
    onclick: () => setOpen(false) }, "–");
  const mark = el("span", { class: "hsa-mark-box" });
  const title = el("h2", { class: "hsa-title" });
  const panel = el("section", { class: "hs-assistant-panel", role: "dialog", hidden: true },
    el("header", { class: "hsa-head" },
      mark,
      title,
      tools,
      menu, expandBtn, minBtn),
    body);
  const dot = el("span", { class: "hsa-unread", hidden: true, "aria-hidden": "true" });
  const button = el("button", { type: "button", class: "hs-assistant-button", onclick: () => setOpen(true) });

  // keys stay in the panel: Enter / Esc must not reach a task modal or the board underneath
  panel.addEventListener("keydown", (e) => {
    e.stopPropagation();
    if (e.key === "Escape") { e.preventDefault(); if (menu.open) menu.open = false; else setOpen(false); }
  });
  input.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && s.about && !e.defaultPrevented) { e.preventDefault(); e.stopPropagation(); setAbout(null); return; }
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) { e.preventDefault(); submit(); }
  });
  document.addEventListener("click", (e) => { if (menu.open && !menu.contains(e.target)) menu.open = false; });

  s.ui = { panel, body, tools, mark, title, button, dot, list, end: keepAtEnd(list), typing, about, ideasLink, say: sentence(doing, true), working, stopBtn, modeCard, chip, ctx, expandBtn, input, sendBtn, chips, grow: growField(input) };
  s.ui.checkTop = watchTop(list, () => s.pager?.older());
  document.body.append(button, panel);
  drawPersona();
  onPersona(() => { drawPersona(); render(); });
  setExpanded(!!readState().expanded, false);
  watchPlacement();
}

// drawPersona: the name and the picture on the button, the panel's head and the message field
function drawPersona() {
  const { panel, button, mark, title, input, dot } = s.ui;
  const name = personaName();
  input.placeholder = `Ask ${name}…`;
  input.setAttribute("aria-label", `Message to ${name}`);
  panel.setAttribute("aria-label", `${name}, the HobStack assistant`);
  title.textContent = title.title = name;
  mark.replaceChildren(personaMark("hsa-mark", "panel"));
  button.title = `Ask ${name}, the HobStack assistant`;
  button.setAttribute("aria-label", `Ask ${name}`);
  button.replaceChildren(personaMark("hsa-star", "ask"), el("span", { class: "hsa-btn-label", "aria-hidden": "true" }, `Ask ${name}`), dot);
}

function grow() { s.ui.grow(); }

// setAbout: the next message replies to a suggestion (null = to none); the bar over the field says which
function setAbout(b) {
  s.about = b ? { id: b.id, title: b.title } : null;
  s.ui.about.hidden = !b;
  s.ui.about.replaceChildren(...(b ? [
    el("div", { class: "reply-bar-main" }, el("span", { class: "reply-bar-who" }, b.tool === "ask_question" ? "About the question" : "About the suggestion"), el("span", { class: "reply-bar-text" }, b.title)),
    el("button", { type: "button", class: "reply-bar-close", title: "Cancel the reply", "aria-label": "Cancel the reply", onclick: () => { setAbout(null); focusChat(); } }, "×")] : []));
  if (!b) return;
  s.page?.show();
  s.ui.input.focus();
}

// ---------- the files of the next message ----------
function addFiles(list) {
  s.files.push(...list);
  drawFiles();
  s.ui.input.focus();
}
function drawFiles() {
  s.ui.chips.replaceChildren(...pendingFiles(s.files, (f) => { s.files = s.files.filter((x) => x !== f); drawFiles(); }));
}
// filesNode: what a sent message carries: pictures (a click opens them in the viewer), the rest as links
function filesNode(files) {
  const base = (f) => `/api/assistant/files/${encodeURIComponent(f.stored)}`;
  const pictures = files.filter((f) => f.mime.startsWith("image/"));
  return el("div", { class: "attachments" }, files.map((f) => (pictures.includes(f)
    ? el("a", { href: base(f), title: f.name, onclick: (e) => { e.preventDefault(); openImage(pictures.map((p) => ({ src: base(p), name: p.name, base: base(p) })), pictures.indexOf(f)); } },
      el("img", { src: base(f), alt: f.name }))
    : el("a", { class: "file-link", href: base(f), target: "_blank", rel: "noopener" }, f.name))));
}

function setOpen(on, { focus = true } = {}) {
  if (!s.ui) return;
  const { panel, button } = s.ui;
  if (on) {
    // opened over a modal (task, file view, code explorer) only on purpose: it goes above that modal's overlay
    panel.classList.toggle("over-modal", !!document.querySelector(".modal-overlay, .fv-overlay, .cx-overlay"));
    panel.hidden = false;
    viewingChanged();
    render();
    grow(); // a draft typed on Kai's page: it could not be measured while the panel was hidden
    scrollDown();
    if (focus) s.ui.input.focus();
  } else {
    panel.hidden = true;
    viewingChanged();
    panel.classList.remove("over-modal");
    if (panel.contains(document.activeElement)) button.focus();
  }
  button.hidden = on || noButton();
  saveState({ open: on });
  placeButton();
}

function setExpanded(on, save = true) {
  const { panel, expandBtn } = s.ui;
  panel.classList.toggle("expanded", on);
  expandBtn.textContent = on ? "⤡" : "⤢";
  expandBtn.setAttribute("aria-label", on ? "Make smaller" : "Expand");
  expandBtn.title = on ? "Make smaller" : "Expand";
  if (save) saveState({ expanded: on });
  scrollDown();
}

// placeButton: the button and the panel move left of the agent panel when it covers the bottom-right corner
// (drawer, docked or floating chat: whatever the layout, its box on screen decides)
let placeQueued = false;
// noButton: hidden in Settings, and on the pages that are a conversation themselves (its own, an agent's chat page)
const noButton = () => !!s.page || !!s.prefs.hidden || /^#\/p\/\d+\/chat\b/.test(location.hash);
window.addEventListener("hashchange", () => { if (s.ui) s.ui.button.hidden = !s.ui.panel.hidden || noButton(); });

function placeButton() {
  if (placeQueued) return;
  placeQueued = true;
  requestAnimationFrame(() => {
    placeQueued = false;
    let right = 0;
    const c = [...document.querySelectorAll(".console")].find((n) => !n.hidden && n.isConnected && !n.closest(".view-pending"));
    if (c) {
      const r = c.getBoundingClientRect();
      const W = window.innerWidth, H = window.innerHeight;
      if (r.width && r.right > W - 80 && r.bottom > H - 80 && r.left > 0) right = Math.max(0, W - r.left);
    }
    document.documentElement.style.setProperty("--hsa-right", right + "px");
  });
}
function watchPlacement() {
  new MutationObserver(placeButton).observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ["class", "hidden"] });
  window.addEventListener("resize", placeButton);
  placeButton();
}

function scrollDown() {
  if (!s.ui) return;
  requestAnimationFrame(() => s.ui.end.end());
}

// render: the whole panel from the state (the conversation is short: up to 200 rows)
function render() {
  // its avatar shows what it does; an answer the user stopped is no reason to be happy
  const began = s.status.working && !s.wasWorking; // a new answer
  if (began) s.stopped = false;
  s.wasWorking = !!s.status.working;
  setBotState("kai", assistantState(s.status), s.status.error ? "failed" : s.stopped ? "stopped" : "done");
  if (!s.ui) return;
  const { list, typing, working, stopBtn, modeCard, chip, button, dot, sendBtn } = s.ui;
  const stick = s.ui.end.atEnd();
  button.hidden = !s.ui.panel.hidden || noButton();
  dot.hidden = !s.status.unread || !!button.querySelector(".bot-live"); // an avatar shows it with its face
  chip.textContent = modeLabel(s.prefs.mode);
  chip.classList.toggle("unset", !s.prefs.mode);
  // the context of the session, against the limit after which a fresh session starts
  drawContext(s.ui.ctx, s.status.context, s.status.contextLimit);

  drawSuggestions();
  s.ui.ideasLink.hidden = !ideas.length;
  s.ui.ideasLink.textContent = `${ideas.length} ${ideas.length === 1 ? "suggestion" : "suggestions"} for you →`;

  const shown = s.messages.filter((m) => chatShows(m, s.batches.get(m.batchId)));
  const rows = [];
  if (!shown.length) rows.push(emptyNode());
  const local = [...s.local];
  for (const m of shown) {
    rows.push(keptNode(m));
    while (local.length && local[0].after <= (m.id || 0)) rows.push(openedNode(local.shift()));
  }
  for (const o of local) rows.push(openedNode(o));
  if (s.status.working) {
    rows.push(typing);
    if (began || !typing.isConnected) s.ui.say.reset(doingText(s.status) || "Thinking");
    else if (doingText(s.status)) s.ui.say(doingText(s.status));
  }
  list.replaceChildren(...rows);

  const says = s.status.working ? `${personaName()} is typing` : "";
  if (working.textContent !== says) working.textContent = says;
  stopBtn.hidden = !s.status.working;
  sendBtn.textContent = s.status.working ? "Queue" : "Send";
  sendBtn.title = s.status.working ? "It answers after the current answer" : "";
  drawModes(modeCard);
  s.page?.onChange?.(s.status, s.messages.length > 0);
  if (stick) scrollDown();
}

// drawContext: how full the conversation's context is, as a small ring in the panel's head (the numbers in its tooltip).
// It stays quiet: muted until 80% of the limit, amber from there, red at the limit; nothing before the first answer.
function drawContext(box, used, limit) {
  if (!used) { box.replaceChildren(); return; }
  const k = (n) => (n >= 1e6 ? (n / 1e6).toFixed(1).replace(/\.0$/, "") + "M" : Math.round(n / 1000) + "K");
  const f = limit > 0 ? Math.min(used / limit, 1) : 0;
  const R = 6, C = 2 * Math.PI * R;
  box.className = "hsa-context" + (f >= 1 ? " bad" : f >= 0.8 ? " warn" : "");
  box.title = limit > 0
    ? `Context ${k(used)} of ${k(limit)} tokens. Past it, the next message starts a fresh session with a short recap (Assistant settings).`
    : `Context ${k(used)} tokens (no limit set in Assistant settings).`;
  box.setAttribute("aria-label", box.title);
  box.replaceChildren(svg("svg", { viewBox: "0 0 16 16", width: 16, height: 16, "aria-hidden": "true" },
    svg("circle", { class: "hsa-ctx-track", cx: 8, cy: 8, r: R }),
    limit > 0 ? svg("circle", { class: "hsa-ctx-fill", cx: 8, cy: 8, r: R, "stroke-dasharray": `${(f * C).toFixed(2)} ${C.toFixed(2)}`,
      transform: "rotate(-90 8 8)" }) : null));
}

function emptyNode() {
  const ask = (q) => el("button", { type: "button", class: "hsa-suggest", onclick: () => send(q) }, q);
  return el("div", { class: "hsa-empty" },
    el("p", { class: "hsa-bubble hsa-hello" }, `I'm ${personaName()}. I know HobStack: where things are, how they work, and why something is stuck. I can open the right page, or make the change for you.`),
    el("div", { class: "hsa-suggests" },
      ask("How do I add a hook?"),
      ask("Why did my team stop?"),
      ask("Where do I change the Claude account?")));
}

// keptNode: a message is drawn once: its pictures and its place stay across redraws (a change card changes, so it is redrawn)
const drawn = new WeakMap();
const paths = pathLinker(0, () => 0); // the files it names open with a click
function keptNode(m) {
  if (m.role === "batch" || (m.about && m.role === "assistant")) return messageNode(m);
  if (!drawn.has(m)) drawn.set(m, messageNode(m));
  return drawn.get(m);
}

function messageNode(m) {
  if (m.role === "batch") return batchNode(s.batches.get(m.batchId), m);
  if (m.role === "user") {
    const about = m.about && s.batches.get(m.about);
    return el("div", { class: "hsa-msg hsa-user" }, about ? el("div", { class: "msg-quote" }, el("span", { class: "msg-quote-text" }, about.title)) : null, el("div", { class: "hsa-bubble" }, userText(m.text || "")), m.files?.length ? filesNode(m.files) : null);
  }
  if (m.role === "event") {
    const span = el("span", {}, m.text || "");
    linkRoutes(span); // e.g. the deleted account's row names #/kai/settings
    const linked = !!span.querySelector("a");
    const needsAccount = !linked && !m.about && !(m.text || "").startsWith("Going on after #") && /sign|log ?in|account|not installed|cannot start|claude/i.test(m.text || "");
    return el("div", { class: "hsa-msg hsa-event" }, span,
      needsAccount ? el("a", { href: "#/settings/accounts", class: "hsa-route" }, "Claude accounts →") : null);
  }
  const body = renderMarkdown(m.text || "");
  linkRoutes(body);
  paths.linkPlain(body);
  // "aside": what it says before it looks something up; the answer comes after it
  return el("div", { class: "hsa-msg hsa-answer" }, el("div", { class: "hsa-bubble" }, body), madeNode(m), choicesNode(m.choices, (text) => send(text)));
}

// madeNode: under the summary of an accepted suggestion, the changes behind it, folded, each with its Undo
const madeOpen = new Set(); // message ids
function madeNode(m) {
  const list = madeFor(m, s.messages, s.batches);
  if (!list.length) return null;
  const box = el("details", { class: "hsa-made", open: madeOpen.has(m.id) },
    el("summary", {}, `${list.length} ${list.length === 1 ? "change" : "changes"}`),
    el("ul", {}, list.map((b) => el("li", { class: "hsa-made-row", "data-batch": b.id },
      el("span", { class: "hsa-made-what" + (b.status === "undone" ? " undone" : "") }, b.title,
        b.projectName && !(b.title || "").includes(b.projectName) ? el("span", { class: "hsa-made-more" }, b.projectName) : null,
        b.changes?.length ? el("span", { class: "hsa-made-more" }, b.changes.map((c) => c.label).join(", ")) : null),
      b.status === "undone" ? el("span", { class: "hsa-made-more" }, "Undone")
        : batchActions(b.status, b.noUndo, b.tool).map((a) => el("button", { type: "button", class: "btn small ghost", "aria-label": `Undo: ${b.title}`, onclick: (e) => decide(b, a, e.currentTarget) }, ACTION_TEXT[a]))))));
  box.addEventListener("toggle", () => { if (box.open) madeOpen.add(m.id); else madeOpen.delete(m.id); });
  return box;
}

// batchNode: a change card. Each line is "<label>: <from> → <to>"; long values are cut with a "more" toggle.
const ACTION_TEXT = { apply: "Apply", drop: "Drop", undo: "Undo", never: "Don't suggest this again" };
const actionText = (b, a) => (a === "drop" && isSuggestion(b) ? "Not now" : a === "never" && b.tool === "ask_question" ? "Don't ask again" : ACTION_TEXT[a]);
// bare: only its inside, for a suggestion opened in the work column, under its title.
function batchNode(b, m, bare = false) {
  if (!b) return el("div", { class: "hsa-msg hsa-event" }, el("span", {}, m.text || "A change"));
  const st = batchStatus(b.status, b.tool);
  const value = (text, cls) => {
    const c = clipValue(text);
    const span = el("span", { class: cls }, c.short);
    if (!c.cut) return span;
    const more = el("button", { type: "button", class: "hsa-more", onclick: () => {
      const open = more.textContent === "more";
      span.textContent = open ? c.full : c.short;
      span.classList.toggle("full", open);
      more.textContent = open ? "less" : "more";
    } }, "more");
    return el("span", { class: "hsa-val-wrap" }, span, more);
  };
  const lines = (b.changes || []).map((c) => el("li", { class: "hsa-change" },
    el("span", { class: "hsa-change-label" }, c.label),
    c.from ? value(c.from, "hsa-from") : null,
    c.from ? el("span", { class: "hsa-arrow", "aria-hidden": "true" }, "→") : null,
    c.full ? el("span", { class: "hsa-to full" }, c.to) : value(c.to, "hsa-to")));
  // the keys an MCP server needs: typed here and sent only with Apply (kept in memory while the panel redraws)
  const keys = b.status === "proposed" ? b.keys || [] : [];
  const typed = s.keyDrafts.get(b.id) || {};
  const keyRows = keys.map((k) => el("label", { class: "hsa-key" },
    el("span", { class: "hsa-key-name" }, k),
    el("input", { type: "password", class: "hsa-key-input", autocomplete: "off", spellcheck: "false", value: typed[k] || "",
      placeholder: "value", "aria-label": `Value of ${k}`,
      oninput: (e) => { s.keyDrafts.set(b.id, { ...(s.keyDrafts.get(b.id) || {}), [k]: e.target.value }); } })));
  const buttons = batchActions(b.status, b.noUndo, b.tool).map((a) => el("button", {
    type: "button", class: "btn small" + (a === "apply" ? " primary" : a === "undo" ? "" : " ghost"),
    onclick: (e) => decide(b, a, e.currentTarget),
  }, actionText(b, a)));
  if (isSuggestion(b) && b.status === "proposed") buttons.splice(b.tool === "suggest_idea" ? 1 : 0, 0, el("button", { type: "button", class: "btn small", "data-focus": `reply-${b.id}`, onclick: () => setAbout(b) }, "Reply"));
  // a question: the answers to choose from, or the user's own words (kept while the chat redraws)
  let answers = null;
  if (b.options?.length) {
    const own = el("input", { class: "hsa-answer-input", type: "text", "data-focus": `own-${b.id}`, maxlength: "1000", placeholder: "Or write your own answer", "aria-label": "Your answer",
      value: s.keyDrafts.get(b.id) || "", oninput: (e) => { s.keyDrafts.set(b.id, e.target.value); },
      onkeydown: (e) => { if (e.key === "Enter" && !e.isComposing) { e.preventDefault(); decide(b, "answer", own, own.value); } } });
    answers = el("div", { class: "hsa-answers" },
      b.options.map((o) => el("button", { type: "button", class: "btn small", onclick: (e) => decide(b, "answer", e.currentTarget, o) }, o)),
      el("div", { class: "hsa-answer-own" }, own, el("button", { type: "button", class: "btn small", onclick: () => decide(b, "answer", own, own.value) }, "Answer")));
  }
  return el("div", { class: `hsa-msg hsa-card hsa-card-${st.tone}`, "data-batch": b.id },
    bare ? null : el("div", { class: "hsa-card-head" },
      el("span", { class: `hsa-card-status ${st.tone}` }, st.text),
      el("strong", { class: "hsa-card-title" }, b.title || m.text || "Change"),
      el("span", { class: "hsa-card-id" }, `#${b.id}`)),
    // which project it is about, when the title does not say
    !bare && b.projectName && !(b.title || "").includes(b.projectName)
      ? el("a", { class: "hsa-card-project", href: `#/p/${b.projectId}` }, b.projectName) : null,
    lines.length ? el("ul", { class: "hsa-changes" }, lines) : null,
    keyRows.length ? el("div", { class: "hsa-keys" },
      el("p", { class: "hsa-keys-hint" }, `Keys for this server. They go only to HobStack's Library, never to ${personaName()}.`), keyRows) : null,
    answers,
    b.then && (b.status === "proposed" || b.status === "applied")
      ? el("p", { class: "hsa-card-then" }, el("span", { class: "hsa-change-label" }, b.tool === "suggest_idea" ? "What I would do" : "Then"), " ", b.then) : null,
    b.note && b.status === "proposed" ? el("p", { class: "hsa-card-note" }, b.note) : null,
    b.noUndo && !isSuggestion(b) && (b.status === "proposed" || b.status === "applied") ? el("p", { class: "hsa-card-final" }, b.tool === "do_action" ? "This card has no Undo" : "Can't be undone") : null,
    b.error ? el("p", { class: "hsa-card-error" }, b.error) : null,
    buttons.length ? el("div", { class: "hsa-card-actions" }, buttons) : null);
}

// suggestionBody: a suggestion or a question in the work column (kai-work.js), its title is on the row above
export const suggestionBody = (b) => batchNode(b, {}, true);

// decide: Apply / Drop / Undo / Never on a card, or the answer to a question; the answer is the card's new state (the "batch" event brings it to other tabs)
async function decide(b, action, btn, text = "") {
  const buttons = [...(btn.closest(".hsa-card, .hsa-made-row")?.querySelectorAll("button") || [])];
  buttons.forEach((x) => { x.disabled = true; });
  try {
    // the page goes along: the assistant may go on from here after an Apply
    const body = action === "answer" ? { text, page: currentPage() } : action !== "apply" ? {} : { page: currentPage(), ...(b.keys?.length ? { keys: s.keyDrafts.get(b.id) || {} } : {}) };
    const v = await api(`/api/assistant/batches/${b.id}/${action}`, { method: "POST", body });
    if (v?.id) s.batches.set(v.id, v);
    if (v?.status && v.status !== "proposed") s.keyDrafts.delete(b.id);
    if (isSuggestion(b) && (action === "apply" || action === "answer")) s.page?.show(); // its summary comes in the chat
  } catch (err) {
    toast(err.message);
    buttons.forEach((x) => { x.disabled = false; });
  }
  render();
}

function openedNode(o) {
  return el("div", { class: "hsa-msg hsa-event" }, el("span", {}, "Opened the page"),
    el("a", { href: o.route, class: "hsa-route", title: o.route }, "Open it again →"));
}

// linkRoutes: app routes written in an answer ("#/p/3/hooks", `#/p/3/hooks`, [Hooks](#/p/3/hooks)) become links
function linkRoutes(root) {
  for (const code of [...root.querySelectorAll("code")]) {
    if (code.closest("pre")) continue;
    if (isRoute(code.textContent)) code.replaceWith(routeLink(code.textContent.trim(), ""));
  }
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, {
    acceptNode: (n) => (n.parentElement?.closest("pre, code, a") ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT),
  });
  const texts = [];
  while (walker.nextNode()) texts.push(walker.currentNode);
  for (const t of texts) {
    const parts = splitRoutes(t.nodeValue);
    if (parts.length === 1 && typeof parts[0] === "string") continue;
    t.replaceWith(...parts.map((p) => (typeof p === "string" ? p : routeLink(p.route, p.label))));
  }
}
function routeLink(route, label) {
  return el("a", { href: route, class: "hsa-route", title: route }, (label || "Open it") + " →");
}

// drawModes: the first-use card (no mode chosen yet), above the input; the input works before choosing
function drawModes(box) {
  if (s.prefs.mode) { box.hidden = true; box.replaceChildren(); return; }
  if (!box.hidden && box.childElementCount) return; // already drawn: keep the focus on its buttons
  box.hidden = false;
  box.replaceChildren(
    el("p", { class: "hsa-modes-title" }, "How should I work?"),
    el("p", { class: "hint" }, "Until you choose, every change is proposed. You can change it in Assistant settings."),
    el("div", { class: "hsa-mode-list" }, MODES.map(([key, title, text]) =>
      el("button", { type: "button", class: "hsa-mode", onclick: () => chooseMode(key) },
        el("strong", {}, title), el("span", {}, text)))),
    el("p", { class: "hint hsa-modes-now" }, MODES_NOW));
}

async function chooseMode(mode) {
  try {
    s.prefs = await api("/api/assistant/settings", { method: "PUT", body: { mode } });
    s.status = { ...s.status, mode };
    render();
    s.ui.input.focus();
  } catch (err) { toast(err.message); }
}

let turningOn = null; // a skill picked with "/" being turned on: its message waits for it

async function submit() {
  const text = s.ui.input.value.trim(), files = s.files, about = s.about;
  if ((!text && !files.length) || s.sending) return;
  s.sending = true; // an upload takes a while: a second Enter does not send it twice
  s.ui.sendBtn.disabled = true;
  try {
    if (await send(text, files, about?.id)) {
      if (s.about === about) setAbout(null);
      if (s.ui.input.value.trim() === text) s.ui.input.value = ""; // what was typed meanwhile stays
      files.forEach(releaseThumb);
      s.files = s.files.filter((f) => !files.includes(f));
      drawFiles();
      grow();
    }
  } finally { s.sending = false; s.ui.sendBtn.disabled = false; }
}

async function send(text, files = [], about = 0) {
  try {
    await turningOn;
    let d;
    if (files.length) {
      const form = new FormData();
      form.append("text", text);
      form.append("page", JSON.stringify(currentPage()));
      if (about) form.append("about", about);
      for (const f of files) form.append("files", f, f.name);
      d = await upload("/api/assistant/messages", form);
    } else d = await api("/api/assistant/messages", { method: "POST", body: { text, page: currentPage(), about } });
    const msg = d?.message;
    if (msg?.id && !s.ids.has(msg.id)) {
      s.ids.add(msg.id);
      s.messages.push(msg);
    }
    // the server's status after Send: a run that could not start is already working false with its error
    // (its status event may have come before this answer, so no guess here)
    if (d?.status) s.status = { ...s.status, ...d.status };
    render();
    scrollDown();
    return true;
  } catch (err) {
    toast(err.message);
    return false;
  }
}

async function stop() {
  s.stopped = true;
  try { await api("/api/assistant/stop", { method: "POST" }); } catch (err) { toast(err.message); }
}

// newChat: a new Claude session; the earlier messages stay saved but leave the panel
export async function newChat() {
  try {
    await api("/api/assistant/new-chat", { method: "POST" });
  } catch (err) {
    toast(err.status === 409 ? "Wait for the answer (or Stop it), then start a new chat" : err.message);
    return false;
  }
  s.local = [];
  await refreshAssistant();
  return true;
}
