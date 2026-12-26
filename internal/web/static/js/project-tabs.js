import { el } from "./ui.js";
import { projectMark } from "./project-mark.js";
import { needsCount } from "./projects.js";
import { cachedProjects, projectsStale, loadProjects, cachedRemoteProjects, remoteProjectsStale, loadRemoteProjects } from "./project-cache.js";
import { parseTabId, remoteTabId, parseRemoteRoute } from "./machines-logic.js";
import { modKey } from "./code-explorer.js";
import { pruneTabs, WEEK_LEGACY } from "./project-tabs-logic.js";

// project-tabs.js: tabs with the projects, on the top bar's first row (ui.topbar), as in a browser. An open project
// joins the end of the queue on its own (max 8); x / middle click removes it; each tab remembers the last address in the project
// (Stats, Team...); Cmd/Ctrl+1..9 jumps to a tab. All in localStorage; it can be turned off from Settings > App, where
// the tabs not opened for a while can also be closed on their own (pruneTabs; the current tab never).

const KEY = "hobstack-tabs";             // the ids, in the order of the tabs
const ROUTES = "hobstack-tab-routes";    // id -> the last address in the project
const OFF = "hobstack-tabs-off";         // "1" = the tabs are off
const SEEN = "hobstack-tab-seen";        // id -> when the project was last on screen (ms)
const MAX_AGE = "hobstack-tabs-max-age"; // ms after which an unopened tab closes; missing / 0 = never
const REMOTE_INFO = "hobstack-remote-tab-info"; // another machine's tab -> {name, machine}, the last seen, drawn while it connects
const REMOTE_WAIT_MS = 120000; // after a start, a remote tab whose machine has not answered yet shows "connecting" this long
const REMOTE_RETRY_MS = 3000;  // meanwhile its machine's projects are asked again this often
const MAX = 8;
const REFRESH_MS = 15000;
const KEY_HINT = /Mac|iPhone|iPad/.test(navigator.platform) ? "\u2318" : "Ctrl+";                // the projects' state (working / need you) is re-read this often

const strips = new Set(); // the rows of tabs in the top bars on the page

function load(key, fallback) {
  try { return JSON.parse(localStorage.getItem(key) || "null") ?? fallback; } catch { return fallback; }
}

function save(key, value) {
  try { localStorage.setItem(key, JSON.stringify(value)); } catch { /* no localStorage: only on this page */ }
}

function readTabs() {
  const ids = load(KEY, []);
  // this computer's projects are numbers; another machine's are "<machine id>:<project id>" (machines-logic.js)
  return Array.isArray(ids) ? ids.filter((id) => Number.isInteger(id) || parseTabId(id)) : [];
}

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
  const r = pruneTabs(ids, load(SEEN, {}), { now: Date.now(), maxAgeMs: tabMaxAge(), current: currentProject() });
  save(SEEN, r.seen);
  if (r.ids.length === ids.length) return;
  save(KEY, r.ids);
  const routes = load(ROUTES, {});
  dropRoutes(routes, r.ids);
  save(ROUTES, routes);
}

// dropRoutes: forget the addresses of the tabs that are gone (the keys are strings, the local ids numbers)
function dropRoutes(routes, ids) {
  const keep = new Set(ids.map(String));
  for (const k of Object.keys(routes)) if (!keep.has(k)) delete routes[k];
}

function currentProject() {
  const m = (location.hash || "").match(/^#\/p\/(\d+)/);
  if (m) return Number(m[1]);
  const r = parseRemoteRoute(location.hash);
  return r?.pid != null ? remoteTabId(r.mid, r.pid) : null;
}

// hrefOf: where the tab leads: the last address seen in the project, otherwise the board
function hrefOf(id) {
  const r = load(ROUTES, {})[id];
  const remote = parseTabId(id);
  const base = remote ? `#/m/${remote.mid}/p/${remote.pid}` : `#/p/${id}`;
  return typeof r === "string" && (r === base || r.startsWith(base + "/")) ? r : base;
}

// openTab: at every entry on a project address (app.js route). Remembers the address and puts the tab at the end.
export function openTab(id, hash) {
  let ids = readTabs();
  if (!ids.includes(id)) ids.push(id);
  while (ids.length > MAX) {
    const drop = ids.find((x) => x !== id); // the oldest that is not the current one
    ids = ids.filter((x) => x !== drop);
  }
  save(KEY, ids);
  const routes = load(ROUTES, {});
  dropRoutes(routes, ids);
  routes[id] = hash;
  save(ROUTES, routes);
  refreshTabs();
}

function closeTab(id) {
  const ids = readTabs();
  const i = ids.indexOf(id);
  const rest = ids.filter((x) => x !== id);
  save(KEY, rest);
  if (currentProject() === id) location.hash = rest.length ? hrefOf(rest[Math.min(i, rest.length - 1)]) : "#/";
  refreshTabs();
}

// the page's start: remote tabs wait this long for their machine before they read "not connected"
const startedAt = Date.now();
let remoteRetry = null;

function draw(strip, projects) {
  const byId = new Map((projects || []).map((p) => [p.id, p]));
  for (const p of cachedRemoteProjects() || []) byId.set(remoteTabId(p.remote.machineId, p.id), p);
  const cur = currentProject();
  // with the tabs turned off, only the current project's tab
  const ids = tabsEnabled() ? readTabs() : (cur != null ? [cur] : []);
  const info = load(REMOTE_INFO, {});
  let infoChanged = false;
  const waiting = Date.now() - startedAt < REMOTE_WAIT_MS;
  let unresolved = false;
  const tabs = ids.map((id) => {
    const r = parseTabId(id);
    if (byId.has(id)) {
      const p = byId.get(id);
      // another machine's project: its name is kept, so the tab reads right while the machine connects after a start
      if (r && (info[id]?.name !== p.name || info[id]?.machine !== p.remote?.machine)) {
        info[id] = { name: p.name, machine: p.remote?.machine || "" };
        infoChanged = true;
      }
      return { tab: id, p };
    }
    // another machine's project not in the list (connecting after a start, or the machine is off): the tab stays,
    // with its last known name, "connecting" for a while, then "not connected"
    if (!r) return null;
    unresolved = true;
    const known = info[id] || {};
    return { tab: id, state: waiting ? "connecting" : "offline",
      p: { id: r.pid, name: known.name || (waiting ? "Connecting\u2026" : `Project ${r.pid}`), remote: { machineId: r.mid, machine: known.machine || "" }, team: [] } };
  }).filter(Boolean);
  for (const id of Object.keys(info)) if (!readTabs().includes(id)) { delete info[id]; infoChanged = true; } // closed tabs
  if (infoChanged) save(REMOTE_INFO, info);
  // while a remote tab waits for its machine, its projects are asked again (the tunnel comes up a few seconds after a start)
  if (unresolved && waiting && !remoteRetry) {
    remoteRetry = setTimeout(() => {
      remoteRetry = null;
      loadRemoteProjects().then(() => strips.forEach((s) => s.isConnected && draw(s, cachedProjects() || []))).catch(() => {});
    }, REMOTE_RETRY_MS);
  }
  strip.hidden = !tabs.length;
  strip.replaceChildren(...tabs.map(({ tab, p, state }, i) => {
    const needs = needsCount(p);
    // the project's state lives in the tab's tooltip (the bar has no status chips)
    const on = tab === cur;
    const where = p.remote?.machine || "its machine";
    const label = [p.name, p.remote?.machine ? `on ${p.remote.machine}` : "", p.status, p.category, needs ? `${needs} need you` : "",
      state === "connecting" ? `connecting to ${where}\u2026` : state === "offline" ? `${where} is not connected` : ""]
      .filter(Boolean).join(" \u00b7 ");
    return el("a", {
      href: hrefOf(tab), class: "ptab" + (on ? " active" : "") + (p.remote ? " remote" : "") + (state ? " " + state : ""),
      "aria-current": on ? "page" : null, "aria-busy": state === "connecting" ? "true" : null,
      title: i < 9 ? `${label} \u00b7 ${KEY_HINT}${i + 1}` : label,
      onauxclick: (e) => { if (e.button === 1) { e.preventDefault(); closeTab(tab); } },
    },
    projectMark(p, "ptab-ini"),
    p.remote ? el("span", { class: "ptab-remote", "aria-hidden": "true" }, "\u21c4") : null,
    el("span", { class: "ptab-name" }, p.name),
    state === "connecting" ? el("span", { class: "hook-spin ptab-spin", "aria-hidden": "true" }) : null,
    p.status === "Running" ? el("span", { class: "dot working", title: "Working" }) : null,
    needs ? el("span", { class: "ptab-needs", title: `${needs} need you` }, String(needs)) : null,
    el("button", { type: "button", class: "ptab-x", title: "Close tab", "aria-label": `Close ${p.name}`,
      onclick: (e) => { e.preventDefault(); e.stopPropagation(); closeTab(tab); } }, "×"));
  }));
}

// tabStrip: the tabs put in every top bar's first row (ui.topbar). Drawn immediately from the list in memory.
export function tabStrip() {
  const strip = el("nav", { class: "ptabs", "aria-label": "Project tabs", hidden: true });
  strips.add(strip);
  const cached = cachedProjects();
  if (cached) draw(strip, cached);
  return strip;
}

// refreshTabs: redraws the tabs; the projects list from memory, then from the server if it is old
export function refreshTabs(force) {
  for (const s of strips) if (!s.isConnected) strips.delete(s);
  prune();
  const paint = (list) => strips.forEach((s) => draw(s, list));
  const cached = cachedProjects();
  if (cached) paint(cached);
  if (tabsEnabled() ? !readTabs().length : currentProject() == null) return;
  if (force || !cached || projectsStale()) loadProjects().then(paint).catch(() => { /* they stay as they were */ });
  // another machine's tabs: its projects' list (names, state, need you) through the tunnels
  if (readTabs().some(parseTabId) && (force || remoteProjectsStale())) {
    loadRemoteProjects().then(() => paint(cachedProjects() || [])).catch(() => {});
  }
}

window.addEventListener("keydown", (e) => {
  if (!modKey(e) || e.shiftKey || e.altKey || !/^[1-9]$/.test(e.key) || !tabsEnabled()) return;
  const id = readTabs()[Number(e.key) - 1];
  if (id == null) return;
  e.preventDefault();
  location.hash = hrefOf(id);
});

setInterval(() => {
  if (document.visibilityState === "visible" && document.querySelector(".ptabs:not([hidden])")) refreshTabs(true);
}, REFRESH_MS);
