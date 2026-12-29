import { api } from "./api.js";

// viewing.js: tells the server which project the page has open and whether it has focus. While you look at a project,
// HobStack sends no system notifications for it. The server forgets the report after 45 s, so we repeat it every 20 s.
const client = Math.random().toString(36).slice(2) + Date.now().toString(36);
let last = "";
let lastAt = 0;
let kaiOpen = () => false;

let chatOpen = () => 0;
let focus = () => document.hasFocus();

// setFocus: the small window on the desktop (quick.js) counts as looked at while it is open
export function setFocus(f) { focus = f; }

// setChatOpen: workspace.js says whose chat is on screen (an agent's id, 0 = none)
export function setChatOpen(f) { chatOpen = f; }

// setKaiOpen: assistant.js says whether its chat is on screen (its page or the panel)
export function setKaiOpen(f) { kaiOpen = f; }

function projectOf(hash) {
  const m = /^#\/p\/(\d+)/.exec(hash);
  return m ? Number(m[1]) : 0;
}

function report(force) {
  const project = projectOf(location.hash);
  const focused = document.visibilityState === "visible" && focus();
  const kai = kaiOpen();
  // a window over the chat (a task, a question) covers what the agent wrote
  const agent = document.querySelector(".modal-overlay, .hs-dialog-overlay") ? 0 : chatOpen() || 0;
  const key = `${project}:${kai}:${agent}:${focused}`;
  //   // without a change we send only so the report does not expire (and only while it has focus)
  if (!force && key === last && (!focused || Date.now() - lastAt < 20000)) return;
  last = key;
  lastAt = Date.now();
  api("/api/app/viewing", { method: "POST", body: { client, project, kai, agent, focused } }).catch(() => { /* does not matter */ });
}

export function viewingChanged() { report(false); }

export function initViewing() {
  for (const ev of ["focus", "blur", "hashchange", "pageshow"]) window.addEventListener(ev, () => report(false));
  document.addEventListener("visibilitychange", () => report(false));
  //   // page closed: the last report says "no focus"
  window.addEventListener("pagehide", () => {
    try {
      navigator.sendBeacon?.("/api/app/viewing", new Blob([JSON.stringify({ client, project: 0, focused: false })], { type: "application/json" }));
    } catch { /* expires on its own */ }
  });
  setInterval(() => report(false), 5000);
  report(true);
}
