import { el, menuIcon } from "./ui.js";
import { tabMenu } from "./tab-menu.js";
import { projectMark } from "./project-mark.js";
import { needsCount } from "./projects.js";
import { cachedProjects, projectsStale, loadProjects, cachedRemoteProjects, remoteProjectsStale, loadRemoteProjects } from "./project-cache.js";
import { parseTabId, remoteTabId, parseRemoteRoute } from "./machines-logic.js";
import { modKey } from "./code-explorer.js";
import { pruneTabs, waitingTabs, workTabs, pinnedFirst, WEEK_LEGACY } from "./project-tabs-logic.js";
import { assistantLayout, onWorkLayout } from "./work-layout.js";
import { leadsOf, leadFor, currentLeadTab, leadTabId, parseLeadTab, leadTabs, plusChoices } from "./lead-logic.js";
import { agentPicker } from "./agent-picker.js";
import { readRecent } from "./project-switcher.js";
import { refreshTip } from "./rail-tip.js";
import { parseBot, isOwn } from "./bot-logic.js";
import { botMark } from "./bot.js";
import { liveMark, setBotState } from "./bot-live.js";
import { leadState, waitKind } from "./bot-motion.js";
import { personaName, personaMark, personaKey } from "./persona.js";

// project-tabs.js: tabs with the projects, on the top bar's first row (ui.topbar), as in a browser. An open project
// joins the end of the queue on its own (max 8); x / middle click removes it; each tab remembers the last address in the project
// (Stats, Team...); Cmd/Ctrl+1..9 jumps to a tab. All in localStorage; it can be turned off from Settings > App, where
// the tabs not opened for a while can also be closed on their own (pruneTabs; the current tab never). A project with no tab gets
// one, after the others, while something waits on the user there (setWaiting); it leaves by itself once that is settled.
// In the assistant layout (work-layout.js) the tabs are people: Kai first, then the projects' leads ("<project>/<agent>",
// lead-logic.js), each opening its chat; that layout keeps its own lists (listKey).
// A right click on a tab pins it: pinned tabs come first, have the pin (click = unpin) in place of the x, never close by themselves
// and do not count toward the 8.

const KEY = "hobstack-tabs";             // the ids, in the order of the tabs
const ROUTES = "hobstack-tab-routes";    // id -> the last address in the project
const OFF = "hobstack-tabs-off";         // "1" = the tabs are off
const SEEN = "hobstack-tab-seen";        // id -> when the project was last on screen (ms)
const MAX_AGE = "hobstack-tabs-max-age"; // ms after which an unopened tab closes; missing / 0 = never
const REMOTE_INFO = "hobstack-remote-tab-info"; // another machine's tab -> {name, machine}, the last seen, drawn while it connects
const REMOTE_WAIT_MS = 120000; // after a start, a remote tab whose machine has not answered yet shows "connecting" this long
const REMOTE_RETRY_MS = 3000;  // meanwhile its machine's projects are asked again this often
const PINNED = "hobstack-tabs-pinned";    // the pinned tabs' ids, in the order they were pinned
const AWAY = "hobstack-tabs-away";        // project -> what waited there when its tab was closed (waitingTabs)
const WORK_SEEN = "hobstack-tabs-work";     // the assistant's follows whose tab was opened once: closed, it stays closed
const LAST_LEAD = "hobstack-lead-last";   // project -> the lead last talked to there
const MAX = 8;
const REFRESH_MS = 15000;
const KEY_HINT = /Mac|iPhone|iPad/.test(navigator.platform) ? "\u2318" : "Ctrl+";                // the projects' state (working / need you) is re-read this often

const strips = new Set(); // the rows of tabs in the top bars on the page
const kits = new WeakMap(); // a row -> its tabs as drawn: id -> {key, node}

function load(key, fallback) {
  try { return JSON.parse(localStorage.getItem(key) || "null") ?? fallback; } catch { return fallback; }
}

function save(key, value) {
  try { localStorage.setItem(key, JSON.stringify(value)); } catch { /* no localStorage: only on this page */ }
}

const listKey = (key) => (assistantLayout() ? key + "-leads" : key);

function readTabs() {
  let ids = load(listKey(KEY), null);
  if (assistantLayout()) ids = leadTabs(Array.isArray(ids) ? ids : load(KEY, []), cachedProjects() || []); // the first time: from the project tabs
  // this computer's projects are numbers; another machine's are "<machine id>:<project id>" (machines-logic.js)
  return Array.isArray(ids) ? pinnedFirst(ids.filter((id) => Number.isInteger(id) || parseTabId(id) || (assistantLayout() && parseLeadTab(id))), readPins()) : [];
}

function readPins() {
  const ids = load(listKey(PINNED), []);
  if (!Array.isArray(ids)) return [];
  return assistantLayout() ? leadTabs(ids, cachedProjects() || []) : ids;
}

// setPinned: also for a tab that is there only because something waits (it becomes an open one). An unpinned tab counts as just seen.
function setPinned(id, on) {
  const ids = readTabs();
  save(listKey(PINNED), [...readPins().filter((x) => x !== id), ...(on ? [id] : [])]);
  save(listKey(KEY), ids.includes(id) ? ids : [...ids, id]);
  save(listKey(SEEN), { ...load(listKey(SEEN), {}), [id]: Date.now() });
  refreshTabs();
}

// shownTabs: the open tabs (only the current project's with the tabs turned off), then the projects that wait on the user
let waiting = null; // [{id, keys}] (needs-logic.js waitingProjects), null = not read yet
function shownTabs() {
  const cur = currentProject();
  const ids = tabsEnabled() ? readTabs() : cur != null ? [cur] : [];
  const tabOf = (id, agentId) => {
    const lead = assistantLayout() && Number.isInteger(id) ? leadFor((cachedProjects() || []).find((p) => p.id === id), agentId || lastLeads()[id]) : null;
    return lead ? leadTabId(id, lead.id) : id;
  };
  return [...ids, ...waitingTabs(ids, waiting || [], { away: load(AWAY, {}), tabOf })];
}

// setWaiting: what waits on the user in every project, after each read that changed it (app.js)
export function setWaiting(list) {
  if (JSON.stringify(list) === JSON.stringify(waiting)) return;
  const first = waiting === null;
  waiting = list;
  const away = Object.entries(load(AWAY, {})).filter(([id]) => list.some((w) => String(w.id) === id)); // settled: forget it
  save(AWAY, Object.fromEntries(away));
  refreshTabs(!first);
}

// lastLeads: {project: the lead last talked to there}
export function lastLeads() { return load(LAST_LEAD, {}) || {}; }

export function tabsEnabled() {
  try { return localStorage.getItem(OFF) !== "1"; } catch { return true; }
}

export function setTabsEnabled(on) {
  try { on ? localStorage.removeItem(OFF) : localStorage.setItem(OFF, "1"); } catch { /* stays as it was */ }
  refreshTabs();
}

// tabMaxAge: Settings > App "Close tabs I haven't opened for" (ms, 0 = never)
export function tabMaxAge() {
  let v = Number(load(MAX_AGE, 0));
  if (v === WEEK_LEGACY) v = 5 * 24 * 3600e3; // "1 week" now counts 5 weekdays
  return Number.isFinite(v) && v > 0 ? v : 0;
}

export function setTabMaxAge(ms) {
  save(MAX_AGE, ms > 0 ? ms : 0);
  refreshTabs();
}

// prune: notes the current project as seen now and closes the tabs not seen for longer than the setting
function prune() {
  if (!tabsEnabled()) return;
  const ids = readTabs();
  const r = pruneTabs(ids, load(listKey(SEEN), {}), { now: Date.now(), maxAgeMs: tabMaxAge(), current: currentProject(), pinned: readPins() });
  save(listKey(SEEN), r.seen);
  if (r.ids.length === ids.length) return;
  save(listKey(KEY), r.ids);
  const routes = load(listKey(ROUTES), {});
  dropRoutes(routes, r.ids);
  save(listKey(ROUTES), routes);
}

// dropRoutes: forget the addresses of the tabs that are gone (the keys are strings, the local ids numbers)
function dropRoutes(routes, ids) {
  const keep = new Set(ids.map(String));
  for (const k of Object.keys(routes)) if (!keep.has(k)) delete routes[k];
}

function currentProject() {
  const m = (location.hash || "").match(/^#\/p\/(\d+)/);
  if (m) return assistantLayout() ? currentLeadTab(location.hash, cachedProjects(), lastLeads(), readTabs()) : Number(m[1]);
  const r = parseRemoteRoute(location.hash);
  return r?.pid != null ? remoteTabId(r.mid, r.pid) : null;
}

// hrefOf: where the tab leads: the last address seen in the project, otherwise the board
function hrefOf(id) {
  const lead = parseLeadTab(id);
  if (lead) return `#/p/${lead.pid}/chat/${lead.agentId}`; // a person: always the conversation
  const r = load(listKey(ROUTES), {})[id];
  const remote = parseTabId(id);
  const base = remote ? `#/m/${remote.mid}/p/${remote.pid}` : `#/p/${id}`;
  return typeof r === "string" && (r === base || r.startsWith(base + "/")) ? r : base;
}

// openTab: at every entry on a project address (app.js route). Remembers the address and puts the tab at the end.
export function openTab(id, hash) {
  if (assistantLayout() && Number.isInteger(id)) {
    const agentId = Number(/^#\/p\/\d+\/chat\/(\d+)/.exec(hash)?.[1]);
    const p = (cachedProjects() || []).find((x) => x.id === id);
    if (agentId && leadsOf(p).some((a) => a.id === agentId)) save(LAST_LEAD, { ...lastLeads(), [id]: agentId });
    id = currentProject() ?? id;
  }
  const ids = workTabs(readTabs(), [id], { max: MAX, pinned: readPins() }); // over the limit the oldest leaves
  save(listKey(KEY), ids);
  const routes = load(listKey(ROUTES), {});
  dropRoutes(routes, ids);
  routes[id] = hash;
  save(listKey(ROUTES), routes);
  refreshTabs();
}

// openForWork: the assistant gave work to these projects ([{projectId, agentId?, follow?: the follow's id}]): their tabs open, at
// the end and without leaving the page, so it is seen who works. Once per piece of work: a tab closed after that stays closed.
export function openForWork(works) {
  const seen = load(WORK_SEEN, []);
  const fresh = works.filter((w) => w.projectId && !(w.follow && seen.includes(w.follow)));
  if (!fresh.length) return;
  save(WORK_SEEN, [...seen, ...fresh.map((w) => w.follow).filter(Boolean)].slice(-300));
  if (!tabsEnabled()) return;
  const ids = readTabs();
  const tabs = fresh.map(({ projectId, agentId, machineId }) => {
    if (machineId) return remoteTabId(machineId, projectId);
    const p = assistantLayout() ? (cachedProjects() || []).find((x) => x.id === projectId) : null;
    const asked = leadsOf(p).find((a) => a.id === agentId); // written to a lead: that one's tab, else any open one of the project
    const open = !asked && ids.find((id) => parseLeadTab(id)?.pid === projectId);
    const lead = asked || leadFor(p, lastLeads()[projectId]);
    return open || (lead ? leadTabId(projectId, lead.id) : projectId);
  });
  const now = workTabs(ids, tabs, { max: MAX, current: currentProject(), pinned: readPins() });
  if (now.length === ids.length && now.every((id, i) => id === ids[i])) return;
  save(listKey(KEY), now);
  save(listKey(SEEN), { ...load(listKey(SEEN), {}), ...Object.fromEntries(tabs.map((id) => [id, Date.now()])) });
  refreshTabs(true); // a project just made is not in the list yet
}

function closeTab(id) {
  const ids = readTabs();
  const i = ids.indexOf(id);
  const w = waiting?.find((x) => x.id === (parseLeadTab(id)?.pid ?? id));
  if (w) save(AWAY, { ...load(AWAY, {}), [w.id]: w.keys });
  const rest = ids.filter((x) => x !== id);
  save(listKey(KEY), rest);
  save(listKey(PINNED), readPins().filter((x) => x !== id));
  if (currentProject() === id) location.hash = rest.length ? hrefOf(rest[Math.min(i, rest.length - 1)]) : assistantLayout() ? "#/kai" : "#/";
  refreshTabs();
}

// the page's start: remote tabs wait this long for their machine before they read "not connected"
const startedAt = Date.now();
let remoteRetry = null;

function draw(strip, projects) {
  const byId = new Map((projects || []).map((p) => [p.id, p]));
  for (const p of cachedRemoteProjects() || []) byId.set(remoteTabId(p.remote.machineId, p.id), p);
  const cur = currentProject();
  const ids = shownTabs();
  const info = load(REMOTE_INFO, {});
  let infoChanged = false;
  const waiting = Date.now() - startedAt < REMOTE_WAIT_MS;
  let unresolved = false;
  const tabs = ids.map((id) => {
    const r = parseTabId(id), t = parseLeadTab(id);
    if (byId.has(t ? t.pid : id)) {
      const p = byId.get(t ? t.pid : id);
      // another machine's project: its name is kept, so the tab reads right while the machine connects after a start
      if (r && (info[id]?.name !== p.name || info[id]?.machine !== p.remote?.machine)) {
        info[id] = { name: p.name, machine: p.remote?.machine || "" };
        infoChanged = true;
      }
      return { tab: id, p, lead: t ? leadFor(p, t.agentId) : null };
    }
    // another machine's project not in the list (connecting after a start, or the machine is off): the tab stays,
    // with its last known name, "connecting" for a while, then "not connected"
    if (!r) return null;
    unresolved = true;
    const known = info[id] || {};
    return { tab: id, state: waiting ? "connecting" : "offline",
      p: { id: r.pid, name: known.name || (waiting ? "Connecting\u2026" : `Project ${r.pid}`), remote: { machineId: r.mid, machine: known.machine || "" }, team: [] } };
  }).filter(Boolean);
  for (const id of Object.keys(info)) if (!ids.includes(id)) { delete info[id]; infoChanged = true; } // closed tabs
  if (infoChanged) save(REMOTE_INFO, info);
  // while a remote tab waits for its machine, its projects are asked again (the tunnel comes up a few seconds after a start)
  if (unresolved && waiting && !remoteRetry) {
    remoteRetry = setTimeout(() => {
      remoteRetry = null;
      loadRemoteProjects().then(() => strips.forEach((s) => s.isConnected && draw(s, cachedProjects() || []))).catch(() => {});
    }, REMOTE_RETRY_MS);
  }
  const people = assistantLayout();
  strip.hidden = !tabs.length && !people;
  strip.setAttribute("aria-label", people ? "Conversations" : "Project tabs");
  // a tab stays the same element while it shows the same thing: a switch only moves the highlight, nothing blinks under the cursor
  const kept = kits.get(strip) || new Map(), next = new Map();
  const keep = (id, on, key, make) => {
    const was = kept.get(id), node = was?.key === key ? was.node : make();
    node.classList.toggle("active", on);
    if (on) node.setAttribute("aria-current", "page"); else node.removeAttribute("aria-current");
    next.set(id, { key, node });
    return node;
  };
  const pins = tabsEnabled() ? readPins() : [];
  const look = document.documentElement.dataset.theme || ""; // an avatar gets a line around it by the page's color
  const nodes = [...(people ? [keep("kai", /^#\/kai\b/.test(location.hash), personaKey() + look, kaiTab)] : []), ...tabs.map(({ tab, p, state, lead }, at) => {
    const i = people ? at + 1 : at;
    const told = lead ? lead.notice : (p.team || []).find((a) => a.notice)?.notice; // notify_user, until its chat is opened
    const needs = needsCount(p) + (told ? 1 : 0);
    const unread = lead ? lead.unread : (p.team || []).find((a) => a.unread)?.unread; // its message, until its chat is opened
    // the project's state lives in the tab's tooltip (the bar has no status chips)
    const on = tab === cur, pinned = pins.includes(tab);
    const where = p.remote?.machine || "its machine";
    const label = [lead?.name, p.name, p.remote?.machine ? `on ${p.remote.machine}` : "", p.status, p.category, told || (needs ? `${needs} need you` : unread || ""),
      state === "connecting" ? `connecting to ${where}\u2026` : state === "offline" ? `${where} is not connected` : ""]
      .filter(Boolean).join(" \u00b7 ");
    const node = keep(tab, on, JSON.stringify([label, waitKind(p, needs), i, lead?.id, lead?.avatar, p.avatar, state, look, pinned]), () => {
      const mark = leadMark(p, lead, true);
      return el("a", {
        class: "ptab" + (lead ? { needs: " waits", asks: " asks" }[waitKind(p, needs)] || "" : "") + (p.remote ? " remote" : "") + (pinned ? " pinned" : "") + (state ? " " + state : ""),
        "aria-busy": state === "connecting" ? "true" : null,
        title: i < 9 ? `${label} \u00b7 ${KEY_HINT}${i + 1}` : label,
        "data-tip": lead?.name || p.name, "data-tip-sub": lead ? p.name : p.remote?.machine ? `on ${p.remote.machine}` : null,
        "data-tip-more": [p.status, told || (needs ? `${needs} need you` : unread || ""), state === "connecting" ? "connecting\u2026" : state === "offline" ? "not connected" : "", i < 9 ? `${KEY_HINT}${i + 1}` : ""].filter(Boolean).join(" \u00b7 "),
        onauxclick: (e) => { if (e.button === 1) { e.preventDefault(); if (!pinned) closeTab(tab); } },
        oncontextmenu: (e) => {
          if (!tabsEnabled()) return;
          e.preventDefault();
          tabMenu(e, node, [[pinned ? "Unpin" : "Pin", () => setPinned(tab, !pinned)], ["Close tab", () => closeTab(tab)]]);
        },
      },
      mark,
      p.remote ? el("span", { class: "ptab-remote", "aria-hidden": "true" }, "\u21c4") : null,
      lead ? el("span", { class: "ptab-who" }, el("span", { class: "ptab-name" }, lead.name), el("span", { class: "ptab-sub" }, p.name))
        : el("span", { class: "ptab-name" }, p.name),
      state === "connecting" ? el("span", { class: "hook-spin ptab-spin", "aria-hidden": "true" }) : null,
      p.status === "Running" ? el("span", { class: "dot working", title: "Working" }) : null,
      // a lead's avatar has its own "!" (bot-live.js); one without an avatar gets it here; a project shows how many
      needs && !(lead && mark.classList.contains("bot-live")) ? el("span", { class: "ptab-needs", title: `${needs} need you` }, lead ? (waitKind(p, needs) === "asks" ? "?" : "!") : String(needs)) : null,
      // an unread message: the avatar smiles about it; without one, a dot
      unread && !needs && !(lead && mark.classList.contains("bot-live")) ? el("span", { class: "ptab-news", title: "A message you have not read" }) : null,
      pinned ? el("button", { type: "button", class: "ptab-x ptab-pin", title: "Unpin", "aria-label": `Unpin ${lead ? `${lead.name} (${p.name})` : p.name}`,
        onclick: (e) => { e.preventDefault(); e.stopPropagation(); setPinned(tab, false); } }, menuIcon("pin", "")) :
      el("button", { type: "button", class: "ptab-x", title: "Close tab", "aria-label": `Close ${lead ? `${lead.name} (${p.name})` : p.name}`,
        onclick: (e) => { e.preventDefault(); e.stopPropagation(); closeTab(tab); } }, "×"));
    });
    const teller = !lead && !p.remote && ((p.team || []).find((a) => a.notice) || p.team?.find((a) => a.unread));
    node.setAttribute("href", teller ? `#/p/${p.id}/chat/${teller.id}` : hrefOf(tab)); // the last address there
    return node;
  })];
  kits.set(strip, next);
  if (nodes.length !== strip.children.length || nodes.some((n, i) => strip.children[i] !== n)) strip.replaceChildren(...nodes);
  refreshTip();
}

// leadMark: a lead's own avatar (live on its tab), else its project's mark
const botId = (p, a) => `${p.remote ? p.remote.machineId + ":" : ""}a${a.id}`;
function leadMark(p, lead, live = false) {
  const bot = parseBot(lead?.avatar);
  if (!bot || (p.remote && isOwn(bot.shape))) return projectMark(p, "ptab-ini"); // another machine's own shapes are not here
  return live ? liveMark(bot, "ptab-ini", { place: "tab", id: botId(p, lead) }) : botMark(bot, "ptab-ini");
}

// showStates: what every agent does now, for its live avatars; what waits on the user shows on the leads
function showStates(projects) {
  for (const p of [...projects, ...(cachedRemoteProjects() || [])]) {
    const needs = needsCount(p);
    for (const a of p.team || []) setBotState(botId(p, a), leadState(p, a, (a.isRoot ? needs : 0) + (a.notice ? 1 : 0)), a.lastRun);
  }
}

// kaiTab: the assistant's own tab, always the first, never closed
function kaiTab() {
  return el("a", { class: "ptab ptab-kai", href: "#/kai",
    title: `${personaName()} · ${KEY_HINT}1`, "data-tip": personaName(), "data-tip-sub": "Assistant", "data-tip-more": `${KEY_HINT}1` }, personaMark("ptab-ini ptab-persona", "tab"), el("span", { class: "ptab-name" }, personaName()));
}

// leadPlus: "+" in the assistant layout: a list with search over the leads and their projects, "New project" under it
// (the CSS shows this one or the board layout's "+")
const pluses = new Set();
export function leadPlus() {
  const tip = "Talk to a project's lead";
  const button = el("button", { type: "button", class: "tb-plus", title: tip, "aria-label": tip, "aria-haspopup": "listbox", "aria-expanded": "false" }, "+");
  const picker = agentPicker({ what: "lead or project", plural: "leads and projects", button, foot: el("a", { class: "picker-foot", href: "#/setup" }, "+ New project"),
    mark: (c) => leadMark(c.project, c),
    onPick: (c) => { location.hash = parseLeadTab(c.id) ? hrefOf(c.id) : `#/p/${c.id}/tasks`; } });
  picker.el.classList.add("lead-plus");
  picker.update({ choices: plusChoices(cachedProjects() || [], readRecent()), currentId: null });
  pluses.add(picker);
  return picker.el;
}

// tabStrip: the tabs put in every top bar's first row (ui.topbar). Drawn immediately from the list in memory.
export function tabStrip() {
  const strip = el("nav", { class: "ptabs", "aria-label": "Project tabs", hidden: true });
  strips.add(strip);
  const cached = cachedProjects();
  if (cached) draw(strip, cached);
  return strip;
}

// keepStrip: the new page takes the old one's row of tabs as it is (app.js, as the new page shows)
export function keepStrip(from, to) {
  const old = from?.querySelector(".tb-row1 > .ptabs"), fresh = to.querySelector(".tb-row1 > .ptabs");
  if (!old || !fresh || !strips.has(old)) return;
  const top = old.scrollTop, left = old.scrollLeft, focus = old.contains(document.activeElement) ? document.activeElement : null;
  strips.delete(fresh);
  fresh.replaceWith(old);
  old.scrollTop = top;
  old.scrollLeft = left;
  focus?.focus({ preventScroll: true });
  const cached = cachedProjects();
  if (cached) draw(old, cached);
}

// openNewLead: a fresh list may bring a lead that is already on screen (just added): its tab opens now
function openNewLead() {
  const cur = assistantLayout() && tabsEnabled() ? parseLeadTab(currentProject()) : null;
  if (!cur || readTabs().includes(leadTabId(cur.pid, cur.agentId))) return false;
  openTab(cur.pid, location.hash); // draws them all
  return true;
}

// agentDoing: a run of an agent started or ended (the app stream's "doing"): its avatars move at once
export function agentDoing(d) {
  const p = cachedProjects()?.find((x) => x.id === d.projectId), a = p?.team?.find((x) => x.id === d.agentId);
  if (!a) return;
  a.doing = d.doing;
  a.lastRun = d.lastRun;
  showStates([p]);
}

// refreshTabs: redraws the tabs; the projects list from memory, then from the server if it is old
export function refreshTabs(force) {
  for (const s of strips) if (!s.isConnected) strips.delete(s);
  prune();
  for (const p of pluses) if (!p.el.isConnected) pluses.delete(p);
  const paint = (list) => {
    showStates(list);
    strips.forEach((s) => draw(s, list));
    pluses.forEach((p) => p.update({ choices: plusChoices(list, readRecent()), currentId: null }));
  };
  const cached = cachedProjects();
  if (cached) paint(cached);
  if (!assistantLayout() && !shownTabs().length) return;
  if (force || !cached || projectsStale()) loadProjects().then((list) => { if (!openNewLead()) paint(list); }).catch(() => { /* they stay as they were */ });
  // another machine's tabs: its projects' list (names, state, need you) through the tunnels
  if (shownTabs().some(parseTabId) && (force || remoteProjectsStale())) {
    loadRemoteProjects().then(() => paint(cachedProjects() || [])).catch(() => {});
  }
}

window.addEventListener("keydown", (e) => {
  if (!modKey(e) || e.shiftKey || e.altKey || !/^[1-9]$/.test(e.key) || !tabsEnabled()) return;
  const list = assistantLayout() ? [null, ...shownTabs()] : shownTabs(); // the assistant's own tab is the first
  if (Number(e.key) > list.length) return;
  const id = list[Number(e.key) - 1];
  e.preventDefault();
  location.hash = id === null ? "#/kai" : hrefOf(id);
});

onWorkLayout(() => refreshTabs());

setInterval(() => {
  if (document.visibilityState === "visible" && document.querySelector(".ptabs:not([hidden])")) refreshTabs(true);
}, REFRESH_MS);
