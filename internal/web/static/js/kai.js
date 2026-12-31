// kai.js: Kai's own page (#/kai, spec docs/superpowers/specs/2026-12-27-hobstack-kai-general-assistant-design.md): the
// conversation in the center (the same one as the floating panel, assistant.js attachChat) and, on the right, the work of
// every project on this computer (kai-work.js). Stable theme hooks: .kai-page, .kai-chat, .kai-work.
import { el, topbar } from "./ui.js";
import { attachChat, focusChat, newChat, onFollows, onSuggestions, suggestionBody } from "./assistant.js";
import { personaName, personaMark, onPersona } from "./persona.js";
import { workColumn } from "./kai-work.js";
import { kaiTask } from "./kai-task.js";
import { assistantWindow } from "./assistant-window.js";
import { taskOverKai, kaiTaskOf, kaiSettingsOf, kaiIdeaOf } from "./kai-logic.js";

let retry = null; // the open page's takeChat, or null

// retryKaiChat: the app stream came back or a project changed (app.js): the chat is asked again while Kai is not available
export function retryKaiChat() { retry?.(); }

// hash: the page's address; it may hold a task, whose window opens over the page, or the assistant's settings
export async function kaiView(root, hash) {
  let follows = [], closed = false, detach = null, attaching = false;

  // ---- the chat ----
  const state = el("span", { class: "kai-state" }, "");
  const tools = el("div", { class: "hsa-tools" });
  const newBtn = el("button", { type: "button", class: "btn ghost small", hidden: true, onclick: async () => { who.open = false; if (await newChat()) focusChat(); } }, "New chat");
  // no bar above the chat: a small button in the middle, its picture and name; the rest is its menu
  const face = el("span", { class: "kai-face" });
  const title = el("h1", {});
  const whoBtn = el("summary", { class: "chat-who-btn", title: "New chat, mode, settings" }, face, title, el("span", { class: "agent-pick-caret", "aria-hidden": "true" }, "▾"));
  const who = el("details", { class: "chat-who" }, whoBtn,
    el("div", { class: "menu-panel chat-who-panel" },
      el("div", { class: "chat-who-facts" }, state, tools),
      el("div", { class: "chat-who-actions" }, newBtn,
        el("a", { class: "btn ghost small", href: "#/kai/settings", onclick: () => { who.open = false; } }, "Settings…"))));
  who.addEventListener("keydown", (e) => {
    if (e.key !== "Escape" || !who.open) return;
    e.stopPropagation();
    who.open = false;
    whoBtn.focus();
  });
  const closeWho = (e) => { if (!who.contains(e.target)) who.open = false; };
  document.addEventListener("pointerdown", closeWho);
  const offText = el("p", {});
  function drawPersona() {
    face.replaceChildren(personaMark("kai-avatar", "page"));
    title.textContent = title.title = personaName();
    chat.setAttribute("aria-label", `Chat with ${personaName()}`);
    offText.textContent = `${personaName()} is not available right now. The work of your projects still shows here.`;
  }
  const host = el("div", { class: "kai-chat-body" });
  const chat = el("section", { class: "kai-chat" }, // named in drawPersona
    el("header", { class: "kai-head" }, who),
    host);
  drawPersona();
  const stopPersona = onPersona(drawPersona);

  let stateText = "";
  function drawState() { state.textContent = stateText + (stateText && follows.length ? ` · following ${follows.length}` : ""); }

  // ---- the work ----
  const column = workColumn({ ideaBody: suggestionBody, onIdeaClosed: () => { if (kaiIdeaOf(location.hash)) location.hash = "#/kai"; } });

  // narrow windows show one of the two (the CSS hides the other and shows the tabs)
  const page = el("main", { class: "kai-page", "data-tab": "chat" });
  const tabs = el("div", { class: "kai-tabs", role: "group", "aria-label": "Chat or work" }, [["chat", "Chat"], ["work", "Work"]].map(([key, label]) =>
    el("button", { type: "button", "data-tab": key, "aria-pressed": String(key === "chat"), onclick: () => showTab(key) }, label)));
  function showTab(key) {
    page.dataset.tab = key;
    for (const b of tabs.children) b.setAttribute("aria-pressed", String(b.dataset.tab === key));
  }
  page.append(tabs, chat, column.el);
  root.append(topbar("kai"), page);

  // a task opens over this page, wherever its link is (the work, the chat, its own window: Flow, Parent); with Cmd / Ctrl /
  // Shift or the middle button the link opens the project as usual
  let returnTo = ""; // the row that takes the focus back
  const task = kaiTask({ onClose: () => { location.hash = "#/kai"; } });
  const settings = assistantWindow({ onClose: () => { location.hash = "#/kai"; },
    onTab: (tab) => { history.replaceState(null, "", `#/kai/settings/${tab}`); } }); // Back closes the window, it does not walk the tabs
  const onLink = (e) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const a = e.target instanceof Element ? e.target.closest("a[href]") : null;
    const over = a && a.closest(".kai-page, .modal-overlay") ? taskOverKai(a.getAttribute("href")) : "";
    if (!over) return;
    e.preventDefault();
    if (a.dataset.focus) returnTo = a.dataset.focus;
    location.hash = over;
  };
  document.addEventListener("click", onLink);
  function showTask(address) {
    const target = kaiTaskOf(address);
    settings.show(kaiSettingsOf(address));
    column.showIdea(kaiIdeaOf(address));
    task.show(target);
    if (target || !returnTo) return;
    column.focusRow(returnTo);
    returnTo = "";
  }
  showTask(hash);

  const stopFollows = onFollows((list) => { follows = list; drawState(); column.setFollows(list); });

  const stopIdeas = onSuggestions((list) => column.setIdeas(list));

  // takeChat: after the page is on screen (attachChat may wait for the first GET /api/assistant), and again on each refresh
  // while Kai is not available
  const off = el("div", { class: "kai-off" }, offText,
    el("button", { type: "button", class: "btn small", onclick: takeChat }, "Try again"));
  async function takeChat() {
    if (detach || attaching || closed) return;
    attaching = true;
    const back = await attachChat(host, tools, {
      onChange: (status, hasMessages) => {
        stateText = status.working ? "typing…" : status.error ? "needs attention" : "ready";
        drawState();
        newBtn.hidden = !hasMessages;
      },
      show: () => { column.closeIdea(); showTab("chat"); }, // a reply or a yes in a suggestion's window goes on in the chat
      showWork: () => showTab("work"),
      isClosed: () => closed,
    });
    attaching = false;
    if (closed) { back?.(); return; }
    detach = back;
    if (!back) { host.append(off); return; }
    off.remove();
    host.querySelector(".hsa-compose")?.before(column.bar);
    if (window.innerWidth > 1000 && !document.querySelector(".modal-overlay")) focusChat(); // not under a window over the page
  }
  takeChat();

  retry = takeChat;
  return { update: showTask, cleanup: () => {
    closed = true;
    document.removeEventListener("click", onLink);
    document.removeEventListener("pointerdown", closeWho);
    task.destroy();
    settings.destroy();
    column.destroy();
    column.bar.remove();
    if (retry === takeChat) retry = null;
    stopPersona();
    stopFollows();
    stopIdeas();
    detach?.();
  } };
}
