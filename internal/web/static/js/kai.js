// kai.js: Kai's own page (#/kai, spec docs/superpowers/specs/2026-12-27-hobstack-kai-general-assistant-design.md): the
// conversation in the center (the same one as the floating panel, assistant.js attachChat) and, on the right, the work of
// every project on this computer: Needs you (the bell's data), In progress, Review, Queued, Done. The sections and the rows
// come from kai-logic.js (tested). Stable theme hooks: .kai-page, .kai-chat, .kai-work.
import { api } from "./api.js";
import { el, topbar, avatar, toast } from "./ui.js";
import { projectMark } from "./project-mark.js";
import { attachChat, focusChat, newChat, onFollows } from "./assistant.js";
import { personaName, personaMark, onPersona } from "./persona.js";
import { watchNeeds, openNeedsBell } from "./needs-bell.js";
import { openChatNext } from "./workspace.js";
import { agentPicker } from "./agent-picker.js";
import { kaiTask } from "./kai-task.js";
import { taskOverKai, kaiTaskOf, followTone, workSections, visibleRows, taskState, remoteNeeds } from "./kai-logic.js";

const STORE_KEY = "hobstack-kai"; // {project, folded: {section: bool}}
function readPrefs() {
  try { return JSON.parse(localStorage.getItem(STORE_KEY) || "{}") || {}; } catch { return {}; }
}
function savePrefs(patch) {
  try { localStorage.setItem(STORE_KEY, JSON.stringify({ ...readPrefs(), ...patch })); } catch { /* not kept */ }
}

let refresh = null; // the open page's reload, or null

// refreshKaiWork: something in a project changed, or the app stream came back (app.js)
export function refreshKaiWork() { refresh?.(); }

// hash: the page's address; it may hold a task, whose window opens over the page
export async function kaiView(root, hash) {
  let work = null, needs = null, follows = [], failed = "", closed = false, detach = null, attaching = false;
  const showAll = new Set(); // sections shown whole, until the page closes

  // ---- the chat ----
  const state = el("span", { class: "kai-state" }, "");
  const tools = el("div", { class: "hsa-tools" });
  const newBtn = el("button", { type: "button", class: "btn small", hidden: true, onclick: async () => { if (await newChat()) focusChat(); } }, "New chat");
  const face = el("a", { class: "kai-face", href: "#/settings/assistant", title: "Change the name, picture and personality", "aria-label": "Persona settings" });
  const title = el("h1", {});
  const offText = el("p", {});
  function drawPersona() {
    face.replaceChildren(personaMark("kai-avatar"));
    title.textContent = title.title = personaName();
    chat.setAttribute("aria-label", `Chat with ${personaName()}`);
    offText.textContent = `${personaName()} is not available right now. The work of your projects still shows here.`;
  }
  const host = el("div", { class: "kai-chat-body" });
  const chat = el("section", { class: "kai-chat" }, // named in drawPersona
    el("header", { class: "kai-head" }, face,
      el("div", { class: "kai-who" }, title, state),
      tools, newBtn),
    host);
  drawPersona();
  const stopPersona = onPersona(drawPersona);

  let stateText = "";
  function drawState() { state.textContent = stateText + (stateText && follows.length ? ` · following ${follows.length}` : ""); }

  // ---- the work ----
  let shownProject = 0; // the project the column shows; 0 = all of them
  const picker = agentPicker({ what: "project", field: "Project", fit: true, mark: (p) => (p.id ? projectMark(p, "kai-mark") : null),
    onPick: (p) => { savePrefs({ project: p.id }); draw(); } });
  const filter = el("div", { class: "kai-filter" }, picker.el);
  const list = el("div", { class: "kai-sections" });
  const side = el("aside", { class: "kai-work", "aria-label": "Work in every project" }, el("div", { class: "kai-work-head" }, filter), list);

  // narrow windows show one of the two (the CSS hides the other and shows the tabs)
  const page = el("main", { class: "kai-page", "data-tab": "chat" });
  const tabs = el("div", { class: "kai-tabs", role: "group", "aria-label": "Chat or work" }, [["chat", "Chat"], ["work", "Work"]].map(([key, label]) =>
    el("button", { type: "button", "data-tab": key, "aria-pressed": String(key === "chat"), onclick: () => showTab(key) }, label)));
  function showTab(key) {
    page.dataset.tab = key;
    for (const b of tabs.children) b.setAttribute("aria-pressed", String(b.dataset.tab === key));
  }
  page.append(tabs, chat, side);
  root.append(topbar("kai"), page);

  function followNode(r) {
    // a message's follow opens that agent's chat; × is beside the link, not inside it
    return el("div", { class: "kai-follow" },
      el("a", { class: "kai-row", href: r.href, "data-focus": r.key, onclick: () => { if (r.agentId) openChatNext(r.project.id, r.agentId); } },
        el("span", { class: "kai-title" }, r.text),
        el("span", { class: "kai-meta" }, projectMark(r.project, "kai-mark"), el("span", { class: "kai-project" }, r.project.name),
          el("span", { class: `kai-status ${followTone(r.state)}` }, r.state))),
      el("button", { type: "button", class: "kai-unfollow", "data-focus": "x-" + r.key, title: "Stop following", "aria-label": `Stop following ${r.text}`, onclick: async () => {
        try { await api(`/api/assistant/follows/${r.id}`, { method: "DELETE" }); } catch (err) { if (err.status !== 404) { toast(err.message); return; } }
        follows = follows.filter((f) => f.id !== r.id);
        draw();
      } }, "×"));
  }

  function rowNode(r) {
    if (r.key.startsWith("f")) return followNode(r);
    const mark = projectMark(r.project, "kai-mark");
    if (!r.task) {
      return el("a", { class: "kai-row kai-need", href: r.href, "data-focus": r.key }, el("span", { class: "kai-title" }, r.text),
        el("span", { class: "kai-meta" }, mark, el("span", { class: "kai-project" }, r.project.name)));
    }
    const st = taskState(r.task);
    return el("a", { class: "kai-row", href: r.href, "data-focus": r.key }, el("span", { class: "kai-title" }, r.task.title),
      el("span", { class: "kai-meta" }, mark, el("span", { class: "kai-project" }, r.project.name),
        el("span", { class: `kai-status ${st.tone}` }, st.text),
        el("span", { class: "kai-ref" }, r.task.ref),
        r.task.agentName ? el("span", { class: "kai-agent", title: r.task.agentName }, avatar(r.task.agentName, "", 20)) : null));
  }

  function sectionNode(x, prefs) {
    const folded = prefs.folded?.[x.key] ?? x.folded;
    const unread = x.key === "needs" && !needs; // the bell has not read yet: do not say that nothing waits
    const { rows, more } = visibleRows(x, showAll.has(x.key));
    const toggle = el("button", { type: "button", class: "kai-section-head", "data-focus": "head-" + x.key, "aria-expanded": String(!folded), onclick: () => {
      savePrefs({ folded: { ...readPrefs().folded, [x.key]: !folded } });
      draw();
    } }, el("span", {}, x.label), el("span", { class: "kai-count" }, unread ? "" : String(x.rows.length)), el("span", { class: "kai-fold", "aria-hidden": "true" }, "›"));
    const far = x.key === "needs" && !shownProject ? remoteNeeds(needs) : 0;
    return el("section", { class: `kai-section kai-${x.key}` + (x.rows.length ? " has-rows" : "") }, el("h2", {}, toggle),
      folded ? null : el("div", { class: "kai-rows" },
        rows.length ? rows.map(rowNode) : el("p", { class: "kai-none" }, unread ? "Loading…" : x.key === "needs" ? "Nothing needs you." : "None."),
        more ? el("button", { type: "button", class: "btn small ghost", "data-focus": "all-" + x.key, onclick: () => { showAll.add(x.key); draw(x.rows[rows.length].key); } }, `Show all (${x.rows.length})`) : null,
        far ? el("button", { type: "button", class: "btn small ghost", "data-focus": "far", onclick: openNeedsBell }, `${far} more on other machines`) : null));
  }

  // a click needs the same row under the pointer from press to release: a redraw meanwhile waits for the release
  let pressed = false, waiting = false, drawn = "";
  list.addEventListener("pointerdown", () => { pressed = true; });
  const released = () => setTimeout(() => { pressed = false; if (waiting) draw(); }, 0); // after the click itself
  window.addEventListener("pointerup", released);
  window.addEventListener("pointercancel", released);

  // draw: the column from the last reads; nothing changes on the page when they brought nothing new. focusKey: the row
  // that takes the focus (the first one that "Show all" added).
  function draw(focusKey = "") {
    if (closed) return;
    if (pressed && !focusKey) { waiting = true; return; }
    waiting = false;
    const prefs = readPrefs();
    const now = JSON.stringify([failed, work, needs, follows, prefs, [...showAll]]);
    if (now === drawn) return;
    drawn = now;
    const projects = work?.projects || [];
    const pid = projects.some((p) => p.id === prefs.project) ? prefs.project : 0; // a deleted project: all of them
    shownProject = pid;
    const one = projects.find((p) => p.id === pid);
    picker.update({ label: one ? one.name : "All projects", agent: one || null, choices: [{ id: 0, name: "All projects" }, ...projects], currentId: pid });
    filter.hidden = !projects.length;

    const top = list.scrollTop, focus = focusKey || (list.contains(document.activeElement) ? document.activeElement.dataset.focus : "");
    const parts = [];
    if (failed) {
      parts.push(el("div", { class: "kai-failed", role: "alert" }, el("p", {}, `The work could not be loaded: ${failed}`),
        el("button", { type: "button", class: "btn small", "data-focus": "retry", onclick: load }, "Try again")));
    }
    if (work && !projects.length) {
      parts.push(el("div", { class: "kai-none" }, el("p", {}, "No projects yet. Their tasks show here."), el("a", { class: "btn small primary", href: "#/setup" }, "New project")));
    } else if (work) {
      parts.push(...workSections(work, needs, pid, follows).map((x) => sectionNode(x, prefs)));
    } else if (!failed) {
      parts.push(el("p", { class: "kai-none" }, "Loading…"));
    }
    list.replaceChildren(...parts);
    list.scrollTop = top;
    if (focus) [...list.querySelectorAll("a, button")].find((n) => n.dataset.focus === focus)?.focus({ preventScroll: true });
  }

  // load: one read at a time; a change during a read is read once more after it
  let running = false, again = false;
  async function load() {
    if (running) { again = true; return; }
    running = true;
    do {
      again = false;
      try { work = await api("/api/work"); failed = ""; } catch (err) { failed = err.message; }
      draw();
    } while (again && !closed);
    running = false;
  }

  // a task opens over this page, wherever its link is (the work, the chat, its own window: Flow, Parent); with Cmd / Ctrl /
  // Shift or the middle button the link opens the project as usual
  let returnTo = ""; // the row that takes the focus back
  const task = kaiTask({ onClose: () => { location.hash = "#/kai"; } });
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
    task.show(target);
    if (target || !returnTo) return;
    [...list.querySelectorAll("a")].find((n) => n.dataset.focus === returnTo)?.focus({ preventScroll: true });
    returnTo = "";
  }
  showTask(hash);

  refresh = () => { load(); takeChat(); };
  draw();
  const stopNeeds = watchNeeds((d) => { needs = d; draw(); });
  const stopFollows = onFollows((list) => { follows = list; drawState(); draw(); });
  load();

  // takeChat: after the page is on screen (attachChat may wait for the first GET /api/assistant), and again on each refresh
  // while Kai is not available
  const off = el("div", { class: "kai-off" }, offText,
    el("button", { type: "button", class: "btn small", onclick: takeChat }, "Try again"));
  async function takeChat() {
    if (detach || attaching || closed) return;
    attaching = true;
    const back = await attachChat(host, tools, {
      onChange: (status, hasMessages) => {
        stateText = status.working ? "working…" : status.error ? "needs attention" : "ready";
        drawState();
        newBtn.hidden = !hasMessages;
      },
      show: () => showTab("chat"),
      isClosed: () => closed,
    });
    attaching = false;
    if (closed) { back?.(); return; }
    detach = back;
    if (!back) { host.append(off); return; }
    off.remove();
    if (window.innerWidth > 1000) focusChat();
  }
  takeChat();

  const mine = refresh;
  return { update: showTask, cleanup: () => {
    closed = true;
    document.removeEventListener("click", onLink);
    task.destroy();
    picker.close();
    if (refresh === mine) refresh = null;
    window.removeEventListener("pointerup", released);
    window.removeEventListener("pointercancel", released);
    stopNeeds();
    stopPersona();
    stopFollows();
    detach?.();
  } };
}
