// kai-work.js: the work column: Needs you (needs.js), Queued, In progress, Review, Done, from GET /api/work. Kai's page
// shows it for every project, with a list to pick one (kai.js); a lead's page only for its project (workspace.js). The sections
// and the rows come from kai-logic.js (tested). Stable theme hook: .kai-work.
import { api } from "./api.js";
import { el, svg, agentAvatar, toast } from "./ui.js";
import { projectMark } from "./project-mark.js";
import { personaName } from "./persona.js";
import { watchNeeds } from "./needs.js";
import { openChatNext, agentChat } from "./workspace.js";
import { waitBar } from "./wait-bar.js";
import { agentPicker } from "./agent-picker.js";
import { leftPlace } from "./popover-logic.js";
import { followTone, workSections, visibleRows, taskState, remoteNeeds, onUser, waitingRows } from "./kai-logic.js";

const STORE_KEY = "hobstack-kai"; // {project, folded: {section: bool}, min: only the strip of icons shows}
function readPrefs() {
  try { return JSON.parse(localStorage.getItem(STORE_KEY) || "{}") || {}; } catch { return {}; }
}
function savePrefs(patch) {
  try { localStorage.setItem(STORE_KEY, JSON.stringify({ ...readPrefs(), ...patch })); } catch { /* not kept */ }
}

// ICONS: the sections on the strip (24 x 24, strokes)
const ICONS = {
  ideas: ["M9 17.5h6", "M10 20.5h4", "M8.7 14.5a6 6 0 1 1 6.6 0c-.5.4-.8.9-.8 1.5h-5c0-.6-.3-1.1-.8-1.5z"],
  needs: ["M12 7v6", "M12 16.5v.1", "M21 12a9 9 0 1 1-18 0a9 9 0 0 1 18 0"],
  following: ["M2.5 12S6 5.5 12 5.5S21.5 12 21.5 12S18 18.5 12 18.5S2.5 12 2.5 12z", "M14.7 12a2.7 2.7 0 1 1-5.4 0a2.7 2.7 0 0 1 5.4 0"],
  in_progress: ["M21 12a9 9 0 1 1-18 0a9 9 0 0 1 18 0", "M10 8.5v7l5.5-3.5z"],
  review: ["M17.5 11a6.5 6.5 0 1 1-13 0a6.5 6.5 0 0 1 13 0", "M15.7 15.7L20.5 20.5"],
  queued: ["M4 6.5h16", "M4 12h16", "M4 17.5h10"],
  done: ["M4.5 12.5l5 5l10-11"],
  close: ["M13 6l6 6l-6 6", "M5 6l6 6l-6 6"],
  open: ["M11 6l-6 6l6 6", "M19 6l-6 6l6 6"],
};
const icon = (name) => svg("svg", { viewBox: "0 0 24 24", "aria-hidden": "true" }, ICONS[name].map((d) => svg("path", { d })));

const open = new Set(); // the reads of the columns on the page

// refreshWork: something in a project changed, or the app stream came back (app.js)
export function refreshWork() { for (const load of open) load(); }

// openedNeed: the Needs you row just opened; the chat page brings its box into view once it is drawn (workspace.js showNeed)
export const openedNeed = { key: "" };

// workColumn: projectId 0 = every project. Returns { el, bar (the line above the chat's field, wait-bar.js), skipInBar(keys: rows
// the page shows by itself), setFollows(list), setIdeas(list), showIdea(id: the address asks for its window; 0 = no longer), closeIdea(), focusRow(key), destroy() }.
export function workColumn({ projectId = 0, ideaBody = null, onIdeaClosed = null } = {}) {
  let work = null, needs = null, follows = [], ideas = [], failed = "", closed = false;
  const showAll = new Set(); // sections shown whole, until the page closes
  const openIdeas = new Set(); // suggestions opened to read, by id

  const bar = waitBar({ manyProjects: !projectId });
  let skip = new Set();
  const drawBar = () => { if (work && needs) bar.set(waitingRows(work, needs, projectId, skip)); };

  let shownProject = projectId; // the project the column shows; 0 = all of them
  const picker = agentPicker({ what: "project", field: "Project", fit: true, mark: (p) => (p.id ? projectMark(p, "kai-mark") : null),
    onPick: (p) => { savePrefs({ project: p.id }); draw(); } });
  const filter = el("div", { class: "kai-filter" }, picker.el);
  const list = el("div", { class: "kai-sections" });
  const strip = el("div", { class: "kai-strip" });
  const closeBtn = el("button", { type: "button", class: "kai-min", title: "Minimize", "aria-label": "Minimize the work", onclick: () => minimize(true) }, icon("close"));
  const side = el("aside", { class: "kai-work" + (projectId ? " one" : ""), "aria-label": projectId ? "Work in this project" : "Work in every project" },
    el("div", { class: "kai-work-head" }, projectId ? el("span", { class: "kai-work-name" }, "Work") : filter, closeBtn), list, strip);
  // the strip's popup: one section's rows, at its left. It is in the column, so what holds for the rows holds in it too
  const pop = el("div", { class: "kai-pop", role: "dialog", hidden: true, onclick: (e) => { if (e.target.closest("a")) openPop(""); } });
  side.append(pop);
  let popKey = ""; // the section it shows; "" = closed

  // minimize: the column becomes a strip of icons with counts, on every page that has it; an icon opens its section's popup
  function minimize(min) {
    openPop("");
    savePrefs({ min });
    draw();
    (min ? strip.firstElementChild : closeBtn).focus({ preventScroll: true });
  }

  // a suggestion from the strip's list is read in a window; in the open column it opens in place (ideaNode)
  let ideaId = 0; // the one in the window; 0 = closed
  let wanted = 0, addressed = 0; // the one the address asks for: until it is read; once its window is open
  const ideaHead = el("div", { class: "grow" });
  const ideaBox = el("div", { class: "agent-modal-body kai-idea" });
  const ideaDialog = el("div", { class: "modal agent-modal kai-idea-modal", role: "dialog", "aria-modal": "true", tabindex: "-1" },
    el("div", { class: "agent-modal-head" }, icon("ideas"), ideaHead,
      el("button", { type: "button", class: "modal-close", "aria-label": "Close", title: "Close", onclick: () => closeIdea() }, "×")), ideaBox);
  const ideaWindow = el("div", { class: "modal-overlay" }, ideaDialog);
  let downOutside = false;
  ideaWindow.addEventListener("mousedown", (e) => { downOutside = e.target === ideaWindow; });
  ideaWindow.addEventListener("click", (e) => { if (downOutside && e.target === ideaWindow) closeIdea(); });

  function showIdea(id) {
    wanted = id;
    if (!id && addressed && ideaId === addressed) closeIdea();
    addressed = id;
    if (id) draw();
  }

  function openIdea(id) {
    ideaId = id;
    if (popKey) openPop(""); else draw();
    ideaDialog.focus({ preventScroll: true });
  }

  // closeIdea: the focus goes back to the bulb, when there still is one
  function closeIdea() {
    if (!ideaId) return;
    ideaId = 0;
    draw();
    onIdeaClosed?.();
    strip.querySelector(".kai-strip-ideas")?.focus({ preventScroll: true });
  }

  function drawIdea() {
    // whatever project the column shows
    const r = ideaId && workSections(work, needs, 0, [], ideas).find((x) => x.key === "ideas")?.rows.find((x) => x.batch.id === ideaId);
    if (!r) { // closed, or decided meanwhile
      const was = ideaId;
      ideaId = 0;
      ideaWindow.remove();
      if (was) onIdeaClosed?.();
      return;
    }
    const focus = ideaBox.contains(document.activeElement) ? document.activeElement.dataset.focus : "", top = ideaBox.scrollTop;
    ideaDialog.setAttribute("aria-label", r.text);
    ideaHead.replaceChildren(el("h2", {}, r.text), ...(r.project ? [el("span", { class: "kai-meta" }, projectMark(r.project, "kai-mark"), el("span", { class: "kai-project" }, r.project.name))] : []));
    ideaBox.replaceChildren(ideaBody(r.batch));
    if (!ideaWindow.isConnected) document.body.append(ideaWindow);
    ideaBox.scrollTop = top;
    if (focus) ([...ideaBox.querySelectorAll("a, button, input")].find((n) => n.dataset.focus === focus) || ideaDialog).focus({ preventScroll: true });
  }

  function openPop(key) {
    if (key === popKey) return;
    popKey = key;
    pop.scrollTop = 0;
    draw();
    if (key) pop.querySelector("a, button")?.focus({ preventScroll: true });
  }
  const popOutside = (e) => { if (popKey && !pop.contains(e.target) && !strip.contains(e.target)) openPop(""); };
  const popEsc = (e) => {
    if (e.key !== "Escape" || (!popKey && !ideaId) || e.defaultPrevented || document.querySelector(".hs-dialog-overlay")) return;
    e.preventDefault();
    if (ideaId) { closeIdea(); return; }
    const from = popKey;
    openPop("");
    strip.querySelector(`.kai-strip-${from}`)?.focus({ preventScroll: true });
  };
  const popPlace = () => {
    const b = popKey && strip.querySelector(`.kai-strip-${popKey}`);
    if (!b) return;
    const at = leftPlace(b.getBoundingClientRect(), pop.offsetHeight, { width: window.innerWidth, height: window.innerHeight }, side.getBoundingClientRect().top + 8);
    pop.style.right = `${at.right}px`;
    pop.style.top = `${at.top}px`;
  };
  document.addEventListener("pointerdown", popOutside, true);
  document.addEventListener("keydown", popEsc);
  window.addEventListener("resize", popPlace);

  function drawPop(sections) {
    const x = sections.find((s) => s.key === popKey);
    if (!x) popKey = "";
    pop.hidden = !x;
    if (!x) { pop.replaceChildren(); return; }
    const focus = pop.contains(document.activeElement) ? document.activeElement.dataset.focus : "", top = pop.scrollTop;
    pop.setAttribute("aria-label", x.label);
    pop.className = `kai-pop kai-${x.key}` + (x.rows.length ? " has-rows" : "");
    pop.replaceChildren(el("h2", { class: "kai-pop-head" }, el("span", {}, x.label), el("span", { class: "kai-count" }, x.key === "needs" && !needs ? "" : String(x.rows.length))), rowsNode(x));
    popPlace();
    pop.scrollTop = top;
    if (focus) [...pop.querySelectorAll("a, button, input")].find((n) => n.dataset.focus === focus)?.focus({ preventScroll: true });
  }

  function drawStrip(sections) {
    const focus = strip.contains(document.activeElement) ? document.activeElement.dataset.focus : "";
    strip.replaceChildren(
      el("button", { type: "button", class: "kai-strip-btn", "data-focus": "open", title: "Show the work", "aria-label": "Show the work", onclick: () => minimize(false) }, icon("open")),
      ...sections.map((x) => {
        const n = x.rows.length, label = (n ? `${x.label}: ${n}` : x.label) + (x.yours && x.key !== "needs" ? `, ${x.yours} for you` : "");
        return el("button", { type: "button", class: `kai-strip-btn kai-strip-${x.key}` + (n ? " has-rows" : "") + (x.yours ? " yours" : ""), "data-focus": x.key, title: label, "aria-label": label,
          "aria-haspopup": "dialog", "aria-expanded": String(popKey === x.key), onclick: () => openPop(popKey === x.key ? "" : x.key) }, icon(x.key), n ? el("span", { class: "kai-strip-n" }, ((k) => (k > 99 ? "99+" : String(k)))(x.yours || n)) : null);
      }));
    if (focus) [...strip.children].find((n) => n.dataset.focus === focus)?.focus({ preventScroll: true });
  }

  function followNode(r) {
    // a message's follow opens that agent's chat; × is beside the link, not inside it
    return el("div", { class: "kai-follow" },
      el("a", { class: "kai-row", href: r.agentId ? agentChat(r.project.id, r.agentId) : r.href, "data-focus": r.key,
        onclick: () => { if (r.agentId) openChatNext(r.project.id, r.agentId); } },
        el("span", { class: "kai-title" }, r.text),
        el("span", { class: "kai-meta" }, projectMark(r.project, "kai-mark"), el("span", { class: "kai-project" }, r.project.name), r.machine ? el("span", { class: "badge-remote" }, "⇄ " + r.machine) : null,
          el("span", { class: `kai-status ${followTone(r.state)}` }, r.state))),
      el("button", { type: "button", class: "kai-unfollow", "data-focus": "x-" + r.key, title: "Stop following", "aria-label": `Stop following ${r.text}`, onclick: async () => {
        try { await api(`/api/assistant/follows/${r.id}`, { method: "DELETE" }); } catch (err) { if (err.status !== 404) { toast(err.message); return; } }
        follows = follows.filter((f) => f.id !== r.id);
        draw();
      } }, "×"));
  }

  // ideaNode: a suggestion: a press opens its card under it, in place; from the strip's list, in the window
  function ideaNode(r) {
    const id = r.batch.id, min = !!readPrefs().min, on = !min && openIdeas.has(id);
    return el("div", { class: "kai-idea" + (on ? " open" : "") },
      el("button", { type: "button", class: "kai-row", "data-focus": r.key, ...(min ? { "aria-haspopup": "dialog" } : { "aria-expanded": String(on) }), onclick: () => { if (min) { openIdea(id); return; } if (on) openIdeas.delete(id); else openIdeas.add(id); draw(); } },
        el("span", { class: "kai-title" }, r.text),
        r.project && !projectId ? el("span", { class: "kai-meta" }, projectMark(r.project, "kai-mark"), el("span", { class: "kai-project" }, r.project.name)) : null),
      on ? ideaBody(r.batch) : null);
  }

  function rowNode(r) {
    if (r.batch) return ideaNode(r);
    if (r.key.startsWith("f")) return followNode(r);
    const mark = projectMark(r.project, "kai-mark");
    if (r.chat) {
      const c = r.chat;
      return el("a", { class: "kai-row", href: agentChat(r.project.id, c.agentId), "data-focus": r.key, title: `Open the chat with ${c.agentName}`, onclick: () => openChatNext(r.project.id, c.agentId) },
        el("span", { class: "kai-title" }, r.text),
        el("span", { class: "kai-meta" }, projectId ? null : [mark, el("span", { class: "kai-project" }, r.project.name)],
          el("span", { class: "kai-status work" }, "in chat"),
          el("span", { class: "kai-ref" }), el("span", { class: "kai-agent", title: c.agentName }, agentAvatar({ name: c.agentName, avatar: c.agentAvatar }, 20))));
    }
    if (!r.task) {
      return el("a", { class: "kai-row kai-need", href: r.href, "data-focus": r.key, onclick: (e) => { if (!e.metaKey && !e.ctrlKey && !e.shiftKey) openedNeed.key = r.key; } }, el("span", { class: "kai-title" }, r.text),
        projectId ? null : el("span", { class: "kai-meta" }, mark, el("span", { class: "kai-project" }, r.project.name)));
    }
    const st = taskState(r.task);
    return el("a", { class: "kai-row" + (onUser(r.task) ? " kai-need" : ""), href: r.href, "data-focus": r.key }, el("span", { class: "kai-title" }, r.task.title),
      el("span", { class: "kai-meta" }, projectId ? null : [mark, el("span", { class: "kai-project" }, r.project.name)],
        el("span", { class: `kai-status ${st.tone}` }, st.text),
        el("span", { class: "kai-ref" }, r.task.ref),
        r.task.agentName ? el("span", { class: "kai-agent", title: r.task.agentName }, agentAvatar({ name: r.task.agentName, avatar: r.task.agentAvatar }, 20)) : null));
  }

  function sectionNode(x, prefs) {
    const folded = prefs.folded?.[x.key] ?? x.folded;
    const unread = x.key === "needs" && !needs;
    const toggle = el("button", { type: "button", class: "kai-section-head", "data-focus": "head-" + x.key, "aria-expanded": String(!folded), onclick: () => {
      savePrefs({ folded: { ...readPrefs().folded, [x.key]: !folded } });
      draw();
    } }, x.key === "ideas" ? icon("ideas") : null, el("span", {}, x.label), el("span", { class: "kai-count" }, unread ? "" : String(x.rows.length)), el("span", { class: "kai-fold", "aria-hidden": "true" }, "›"));
    return el("section", { class: `kai-section kai-${x.key}` + (x.rows.length ? " has-rows" : "") + (x.yours ? " yours" : "") }, el("h2", {}, toggle), folded ? null : rowsNode(x));
  }

  // rowsNode: a section's rows, in the column or in the popup
  function rowsNode(x) {
    const unread = x.key === "needs" && !needs; // not read yet: do not say that nothing waits
    const { rows, more } = visibleRows(x, showAll.has(x.key));
    const far = x.key === "needs" && !shownProject ? remoteNeeds(needs) : [];
    return el("div", { class: "kai-rows" },
        rows.length ? rows.map(rowNode) : el("p", { class: "kai-none" }, unread ? "Loading…" : x.key === "needs" ? "Nothing needs you." : "None."),
        more ? el("button", { type: "button", class: "btn small ghost", "data-focus": "all-" + x.key, onclick: () => { showAll.add(x.key); draw(x.rows[rows.length].key); } }, `Show all (${x.rows.length})`) : null,
        far.map((r) => el("a", { class: "kai-row kai-need", href: r.href, "data-focus": "far-" + r.href },
          el("span", { class: "kai-title" }, `${r.n} ${r.n === 1 ? "thing needs" : "things need"} you`),
          el("span", { class: "kai-meta" }, el("span", { class: "kai-project" }, r.name), el("span", { class: "badge-remote" }, "⇄ " + r.machine)))));
  }

  // a click needs the same row under the pointer from press to release: a redraw meanwhile waits for the release
  let pressed = false, waiting = false, drawn = "";
  for (const n of [list, pop, ideaBox]) n.addEventListener("pointerdown", () => { pressed = true; });
  const released = () => setTimeout(() => { pressed = false; if (waiting) draw(); }, 0); // after the click itself
  window.addEventListener("pointerup", released);
  window.addEventListener("pointercancel", released);

  // draw: the column from the last reads; nothing changes on the page when they brought nothing new. focusKey: the row
  // that takes the focus (the first one that "Show all" added).
  function draw(focusKey = "") {
    if (closed) return;
    if (pressed && !focusKey) { waiting = true; return; }
    waiting = false;
    const asked = !!wanted && !!work && ideas.some((b) => b.id === wanted);
    if (asked) { ideaId = wanted; wanted = 0; }
    drawBar();
    const prefs = readPrefs();
    const now = JSON.stringify([failed, work, needs, follows, ideas, prefs, popKey, ideaId, [...showAll], [...openIdeas]]);
    if (now === drawn) return;
    drawn = now;
    const projects = work?.projects || [];
    const pid = projectId || (projects.some((p) => p.id === prefs.project) ? prefs.project : 0); // a deleted project: all of them
    shownProject = pid;
    const one = projects.find((p) => p.id === pid);
    picker.update({ label: one ? one.name : "All projects", agent: one || null, choices: [{ id: 0, name: "All projects" }, ...projects], currentId: pid });
    filter.hidden = !projects.length;

    const top = list.scrollTop, focus = focusKey || (list.contains(document.activeElement) ? document.activeElement.dataset.focus : "");
    side.classList.toggle("min", !!prefs.min);
    const sections = work && projects.length ? workSections(work, needs, pid, follows, ideas) : [];
    drawStrip(sections);
    drawPop(prefs.min ? sections : []);
    if (work) drawIdea();
    if (asked) ideaDialog.focus({ preventScroll: true });
    const parts = [];
    if (failed) {
      parts.push(el("div", { class: "kai-failed", role: "alert" }, el("p", {}, `The work could not be loaded: ${failed}`),
        el("button", { type: "button", class: "btn small", "data-focus": "retry", onclick: load }, "Try again")));
    }
    if (work && !projects.length) {
      parts.push(el("div", { class: "kai-none" }, el("p", {}, `No projects yet. Their tasks show here. Ask ${personaName()} to create one, or start it yourself:`), el("a", { class: "btn small primary", href: "#/setup" }, "New project")));
    } else if (work) {
      parts.push(...sections.map((x) => sectionNode(x, prefs)));
    } else if (!failed) {
      parts.push(el("p", { class: "kai-none" }, "Loading…"));
    }
    list.replaceChildren(...parts);
    list.scrollTop = top;
    if (focus) [...list.querySelectorAll("a, button, input")].find((n) => n.dataset.focus === focus)?.focus({ preventScroll: true });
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

  open.add(load);
  draw();
  const stopNeeds = watchNeeds((d) => { needs = d; draw(); });
  load();
  return {
    el: side,
    bar: bar.el,
    skipInBar(keys) { skip = new Set(keys); drawBar(); },
    setFollows(list) { follows = list; draw(); },
    setIdeas(list) { ideas = list; draw(); },
    showIdea,
    closeIdea,
    focusRow(key) { [...list.querySelectorAll("a")].find((n) => n.dataset.focus === key)?.focus({ preventScroll: true }); },
    destroy() {
      closed = true;
      open.delete(load);
      stopNeeds();
      picker.close();
      ideaWindow.remove();
      document.removeEventListener("pointerdown", popOutside, true);
      document.removeEventListener("keydown", popEsc);
      window.removeEventListener("resize", popPlace);
      window.removeEventListener("pointerup", released);
      window.removeEventListener("pointercancel", released);
    },
  };
}
