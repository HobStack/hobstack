// quick.js: the small window beside the assistant's icon on the desktop (quick.html; cmd/hobstack/floating_darwin.go): a click
// on the icon opens it over the app the user is in. It is the same conversation as Kai's page and the panel (assistant.js
// attachChat). Nothing opens in it: a page, a task or a lead's chat comes up in HobStack.
import { el } from "./ui.js";
import { api } from "./api.js";
import { openStream } from "./sse.js";
import { attachChat, focusChat, assistantEvent, assistantResync } from "./assistant.js";
import { personaMark, personaName, onPersona } from "./persona.js";
import { loadShapes } from "./bot.js";
import { loadAppearance } from "./theme.js";
import { initViewing, viewingChanged, setFocus } from "./viewing.js";
import { taskOverKai } from "./kai-logic.js";

const HERE = "#/quick"; // what the assistant is told about where the user is (assistant-logic.js pageContext)
history.replaceState(null, "", HERE);

const tell = (what) => window.webkit?.messageHandlers?.quick?.postMessage(what);
const openInApp = (route) => tell({ open: taskOverKai(route) || route });

let open = true;
setFocus(() => open);

const mark = el("span", {}), title = el("h1", {});
const notices = el("div", { class: "deskchat-notices" });
const host = el("div", { class: "deskchat-chat" });
const iconBtn = (text, label, onclick) => el("button", { type: "button", class: "hsa-icon-btn", "aria-label": label, title: label, onclick }, text);
document.getElementById("quick").append(
  el("header", { class: "deskchat-head" }, mark, title, iconBtn("↗", "Open HobStack", () => tell({ open: "" })), iconBtn("×", "Close", () => tell("close"))),
  notices, host);

// resized by its edges and corners, with the cursor kept by the edge while the window changes under it
for (const edge of ["l", "r", "t", "b", "tl", "tr", "bl", "br"]) {
  const end = () => tell({ resize: "end" });
  document.body.append(el("div", { class: "deskchat-edge", "data-edge": edge, "aria-hidden": "true",
    onpointerdown: (e) => { if (e.button) return; e.preventDefault(); e.currentTarget.setPointerCapture(e.pointerId); tell({ resize: edge }); },
    onpointermove: (e) => { if (e.buttons & 1) tell({ resize: "move" }); },
    onpointerup: end, onpointercancel: end }));
}

function drawPersona() {
  mark.replaceChildren(personaMark("hsa-mark", "quick"));
  title.textContent = personaName();
}
onPersona(drawPersona);

let detach = null, taking = false;
const off = el("div", { class: "deskchat-off" }, el("p", {}, "The assistant is not available right now."),
  el("button", { type: "button", class: "btn small", onclick: takeChat }, "Try again"));
async function takeChat() {
  if (detach || taking) return;
  taking = true;
  detach = await attachChat(host, el("div", {}), { onChange: () => {}, show: () => {}, isClosed: () => false });
  taking = false;
  if (detach) off.remove(); else host.append(off);
  drawPersona();
}

// what the leads told the user (notify_user): the bubble is not shown while this window is open
async function drawNotices() {
  try {
    notices.replaceChildren(...(await api("/api/notices")).map((n) =>
      el("button", { type: "button", class: "deskchat-notice", title: `Open ${n.agentName}'s chat`, onclick: () => openInApp(`#/p/${n.projectId}/chat/${n.agentId}`) },
        el("strong", {}, `${n.agentName}: `), n.text)));
  } catch { /* the next event reads them again */ }
}

// every link to a page of the app, and every page the assistant opens, goes to HobStack
document.addEventListener("click", (e) => {
  const a = e.target instanceof Element && !e.defaultPrevented ? e.target.closest('a[href^="#/"]') : null;
  if (!a) return;
  e.preventDefault();
  openInApp(a.getAttribute("href"));
});
window.addEventListener("hashchange", () => {
  if (location.hash === HERE) return;
  const to = location.hash;
  history.replaceState(null, "", HERE);
  openInApp(to);
});
document.addEventListener("keydown", (e) => {
  if (e.key !== "Escape" || e.defaultPrevented || document.querySelector(".hs-dialog-overlay, .iv-overlay, .fb-overlay, .modal-overlay")) return;
  e.preventDefault();
  tell("close");
});

window.hsQuick = {
  shown: () => { open = true; viewingChanged(); if (detach) focusChat(); else takeChat(); },
  hidden: () => { open = false; viewingChanged(); },
};

initViewing();
openStream("/api/events", {
  onEvent: (ev) => {
    if (ev.type === "assistant") assistantEvent(ev.data);
    if (ev.type === "notices") drawNotices();
    if (ev.type === "appearance") loadAppearance();
    if (ev.type === "avatar_shapes") loadShapes(true).then(drawPersona);
  },
  onResync: () => { assistantResync(); drawNotices(); takeChat(); },
});
await loadAppearance();
await Promise.all([takeChat(), drawNotices()]);
tell("ready");
