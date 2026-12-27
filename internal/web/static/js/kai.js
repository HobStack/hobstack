// kai.js: Kai's own page (#/kai, spec docs/superpowers/specs/2026-12-27-hobstack-kai-general-assistant-design.md): the
// conversation in the center (the same one as the floating panel, assistant.js attachChat) and, on the right, the work of
// every project on this computer: Needs you (the bell's data), In progress, Review, Queued, Done. The sections and the rows
// come from kai-logic.js (tested). Stable theme hooks: .kai-page, .kai-chat, .kai-work.
import { api } from "./api.js";
import { el, topbar, avatar } from "./ui.js";
import { projectMark } from "./project-mark.js";
import { attachChat, focusChat, newChat } from "./assistant.js";
import { watchNeeds, openNeedsBell } from "./needs-bell.js";
import { workSections, visibleRows, taskState, remoteNeeds } from "./kai-logic.js";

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

export async function kaiView(root) {
  let work = null, needs = null, failed = "", closed = false, detach = null;
  const showAll = new Set(); // sections shown whole, until the page closes

  // ---- the chat ----
  const state = el("span", { class: "kai-state" }, "");
  const tools = el("div", { class: "hsa-tools" });
  const newBtn = el("button", { type: "button", class: "btn small", hidden: true, onclick: async () => { if (await newChat()) focusChat(); } }, "New chat");
  const host = el("div", { class: "kai-chat-body" });
  const chat = el("section", { class: "kai-chat", "aria-label": "Chat with Kai" },
    el("header", { class: "kai-head" },
      el("span", { class: "kai-avatar", "aria-hidden": "true" }, "✦"),
      el("div", { class: "kai-who" }, el("h1", {}, "Kai"), state),
      tools, newBtn),
    host);

  // ---- the work ----
  const filter = el("select", { class: "kai-filter", "aria-label": "Project", onchange: () => { savePrefs({ project: Number(filter.value) }); draw(); } });
  const list = el("div", { class: "kai-sections" });
  const side = el("aside", { class: "kai-work", "aria-label": "Work in every project" }, el("div", { class: "kai-work-head" }, filter), list);

  // narrow windows show one of the two (the CSS hides the other and shows the tabs)
  const page = el("main", { class: "kai-page", "data-tab": "chat" });
  const tabs = el("div", { class: "kai-tabs", role: "group", "aria-label": "Chat or work" }, [["chat", "Chat"], ["work", "Work"]].map(([key, label]) =>
    el("button", { type: "button", "aria-pressed": String(key === "chat"), onclick: (e) => {
      page.dataset.tab = key;
      for (const b of tabs.children) b.setAttribute("aria-pressed", String(b === e.currentTarget));
    } }, label)));
  page.append(tabs, chat, side);
  root.append(topbar("kai"), page);

  function rowNode(r) {
    const mark = projectMark(r.project, "kai-mark");
    if (!r.task) {
      return el("a", { class: "kai-row kai-need", href: r.href }, el("span", { class: "kai-title" }, r.text),
        el("span", { class: "kai-meta" }, mark, el("span", { class: "kai-project" }, r.project.name)));
    }
    const st = taskState(r.task);
    return el("a", { class: "kai-row", href: r.href }, el("span", { class: "kai-title" }, r.task.title),
      el("span", { class: "kai-meta" }, mark, el("span", { class: "kai-project" }, r.project.name),
        el("span", { class: `kai-status ${st.tone}` }, st.text),
        el("span", { class: "kai-ref" }, r.task.ref),
        r.task.agentName ? el("span", { class: "kai-agent", title: r.task.agentName }, avatar(r.task.agentName, "", 20)) : null));
  }

  function sectionNode(x, prefs) {
    const folded = prefs.folded?.[x.key] ?? x.folded;
    const { rows, more } = visibleRows(x, showAll.has(x.key));
    const toggle = el("button", { type: "button", class: "kai-section-head", "data-focus": "head-" + x.key, "aria-expanded": String(!folded), onclick: () => {
      savePrefs({ folded: { ...readPrefs().folded, [x.key]: !folded } });
      draw();
    } }, el("span", {}, x.label), el("span", { class: "kai-count" }, String(x.rows.length)), el("span", { class: "kai-fold", "aria-hidden": "true" }, "›"));
    const far = x.key === "needs" && !Number(filter.value) ? remoteNeeds(needs) : 0;
    return el("section", { class: `kai-section kai-${x.key}` + (x.rows.length ? " has-rows" : "") }, el("h2", {}, toggle),
      folded ? null : el("div", { class: "kai-rows" },
        rows.length ? rows.map(rowNode) : el("p", { class: "kai-none" }, x.key === "needs" ? "Nothing needs you." : "None."),
        more ? el("button", { type: "button", class: "btn small ghost", "data-focus": "all-" + x.key, onclick: () => { showAll.add(x.key); draw(); } }, `Show all (${x.rows.length})`) : null,
        far ? el("button", { type: "button", class: "btn small ghost", "data-focus": "far", onclick: openNeedsBell }, `${far} more on other machines`) : null));
  }

  function draw() {
    if (closed) return;
    const prefs = readPrefs();
    const projects = work?.projects || [];
    const pid = projects.some((p) => p.id === prefs.project) ? prefs.project : 0; // a deleted project: all of them
    // the open list of the filter is not redrawn under the user's pointer unless the projects changed
    const key = JSON.stringify(projects.map((p) => [p.id, p.name]));
    if (filter.dataset.key !== key) {
      filter.dataset.key = key;
      filter.replaceChildren(el("option", { value: "0" }, "All projects"), ...projects.map((p) => el("option", { value: String(p.id) }, p.name)));
    }
    filter.value = String(pid);
    filter.hidden = !projects.length;

    const top = list.scrollTop, focus = list.contains(document.activeElement) ? document.activeElement.dataset.focus || document.activeElement.getAttribute("href") : "";
    const parts = [];
    if (failed) {
      parts.push(el("div", { class: "kai-failed", role: "alert" }, el("p", {}, `The work could not be loaded: ${failed}`),
        el("button", { type: "button", class: "btn small", onclick: load }, "Try again")));
    }
    if (work && !projects.length) {
      parts.push(el("div", { class: "kai-none" }, el("p", {}, "No projects yet. Their tasks show here."), el("a", { class: "btn small primary", href: "#/setup" }, "New project")));
    } else if (work) {
      parts.push(...workSections(work, needs, pid).map((x) => sectionNode(x, prefs)));
    } else if (!failed) {
      parts.push(el("p", { class: "kai-none" }, "Loading…"));
    }
    list.replaceChildren(...parts);
    list.scrollTop = top;
    if (focus) [...list.querySelectorAll("a, button")].find((n) => n.dataset.focus === focus || n.getAttribute("href") === focus)?.focus({ preventScroll: true });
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

  refresh = load;
  draw();
  const stopNeeds = watchNeeds((d) => { needs = d; draw(); });
  load();

  // the chat comes after the page is on screen: attachChat may wait for the first GET /api/assistant
  attachChat(host, tools, (status, hasMessages) => {
    state.textContent = status.working ? "working…" : status.error ? "needs attention" : "ready";
    newBtn.hidden = !hasMessages;
  }).then((back) => {
    if (closed) { back?.(); return; }
    detach = back;
    if (back) { if (window.innerWidth > 1000) focusChat(); return; }
    host.append(el("div", { class: "kai-off" }, el("p", {}, "Kai is not available right now. The work of your projects still shows here."),
      el("button", { type: "button", class: "btn small", onclick: () => location.reload() }, "Try again")));
  });

  return () => {
    closed = true;
    if (refresh === load) refresh = null;
    stopNeeds();
    detach?.();
  };
}
