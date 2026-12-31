// project-tabs-logic.js: the pure part of closing the project tabs not opened for a while (project-tabs.js).
// and the tabs of the projects that wait on the user. No DOM; tested in scripts/jstest.
import { parseLeadTab } from "./lead-logic.js";

// waitingTabs: the tabs to add for the projects that wait on the user and have no tab. ids = the open tabs, waiting = [{id, keys}]
// (needs-logic.js waitingProjects), tabOf = the tab a project gets (its lead's), away = {project: the keys there when the user
// closed its tab}: it stays away until something else waits there. agentId = the lead that has something to tell: its own tab, also
// beside another lead's of that project.
export function waitingTabs(ids, waiting, { away = {}, tabOf = (id) => id } = {}) {
  const open = new Set(ids.map((id) => parseLeadTab(id)?.pid ?? id));
  return waiting.filter((w) => w.keys.some((k) => !away[w.id]?.includes(k))).map((w) => ({ w, tab: tabOf(w.id, w.agentId) }))
    .filter(({ w, tab }) => !open.has(w.id) || (w.agentId && parseLeadTab(tab) && !ids.includes(tab))).map(({ tab }) => tab);
}

// pinnedFirst: the tabs with the pinned ones at the start, in the order they were pinned.
export function pinnedFirst(ids, pinned) {
  const first = pinned.filter((id) => ids.includes(id));
  return [...first, ...ids.filter((id) => !first.includes(id))];
}

// workTabs: the tabs after works (just opened, or given work by the assistant) joined them at the end; over max the oldest
// leave, but never the current one nor one just added. The pinned ones stay and do not count.
export function workTabs(ids, works, { max, current = null, pinned = [] }) {
  let out = [...new Set([...ids, ...works])];
  while (out.filter((id) => !pinned.includes(id)).length > max) {
    const drop = out.find((id) => id !== current && !works.includes(id) && !pinned.includes(id));
    if (drop === undefined) break;
    out = out.filter((id) => id !== drop);
  }
  return out;
}

// pruneTabs: ids = the tabs in order, seen = id -> when the project was last on screen (ms), maxAgeMs = 0 for never.
// The current project's time becomes now; a tab with no time yet (opened before the setting) starts counting now;
// the tabs not seen for longer than maxAgeMs close, except the current one and the pinned ones. Only weekday time counts (weekdayMs):
// a tab left on Friday evening does not close over the weekend. Returns the tabs kept and their times.
export function pruneTabs(ids, seen, { now, maxAgeMs = 0, current = null, pinned = [] }) {
  const times = {};
  for (const id of ids) {
    const t = Number(seen?.[id]);
    times[id] = id === current || !Number.isFinite(t) ? now : t;
  }
  const kept = maxAgeMs > 0 ? ids.filter((id) => id === current || pinned.includes(id) || weekdayMs(times[id], now) <= maxAgeMs) : ids.slice();
  const out = {};
  for (const id of kept) out[id] = times[id];
  return { ids: kept, seen: out };
}

// weekdayMs: how much of the time from `from` to `to` (ms) falls on Monday-Friday, in local time.
// Walks day by day (at most 400 days, older tabs are long past any limit anyway).
export function weekdayMs(from, to) {
  if (!(to > from)) return 0;
  let total = 0;
  let t = from;
  for (let i = 0; t < to && i < 400; i++) {
    const d = new Date(t);
    const next = new Date(d.getFullYear(), d.getMonth(), d.getDate() + 1).getTime(); // next local midnight
    const end = Math.min(next, to);
    const day = d.getDay(); // 0 = Sunday, 6 = Saturday
    if (day !== 0 && day !== 6) total += end - t;
    t = end;
  }
  if (t < to) total += (to - t) * 5 / 7; // past the walk: an approximation is enough
  return total;
}

// WEEK_LEGACY: "1 week" used to be 7 calendar days; with weekdays only it is 5 (tabMaxAge maps the old value)
export const WEEK_LEGACY = 7 * 24 * 3600e3;

// TAB_AGES: the choices in Settings > App (ms; 0 = never)
export const TAB_AGES = [
  [0, "Never"],
  [3600e3, "1 hour"],
  [4 * 3600e3, "4 hours"],
  [12 * 3600e3, "12 hours"],
  [24 * 3600e3, "1 day"],
  [3 * 24 * 3600e3, "3 days"],
  [5 * 24 * 3600e3, "1 week"],
];
