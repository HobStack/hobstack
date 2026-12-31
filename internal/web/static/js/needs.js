// needs.js: what waits for the user in every project (GET /api/needs, the same lists as each board's Needs you), read once
// for the whole page: the tabs (project-tabs.js: a project with no tab gets one while something waits there), the work
// columns (kai-work.js), and a toast for what is new in a project that is not on screen. The rows come from needs-logic.js.
import { api } from "./api.js";
import { toast } from "./ui.js";
import { needKeys, toastFor, mergeRemote } from "./needs-logic.js";

const REFRESH_MS = 15000;

let data = null; // the last GET /api/needs
let seen = null; // needKeys of the previous read (null until the first one)
const watchers = new Set(); // called with the data after every read

// currentProject: the project on screen (#/p/<id>...), 0 elsewhere
function currentProject() {
  const m = /^#\/p\/(\d+)/.exec(location.hash);
  return m ? Number(m[1]) : 0;
}

// load: one read of /api/needs, then the watchers and the toast for what is new. A call while a read is running (an action
// that just finished) waits for it and reads once more, so the result is never older than the call.
let running = null;
let again = false;
async function load() {
  if (running) {
    again = true;
    return running;
  }
  running = (async () => {
    do {
      again = false;
      try {
        // this computer's, plus what waits on the other machines (machines.js; none = an empty list)
        const [local, remote] = await Promise.all([api("/api/needs"), api("/api/machines/needs").catch(() => [])]);
        data = mergeRemote(local, remote);
      } catch {
        continue; // the server is restarting or gone: keep what we have, the next tick tries again
      }
      const news = toastFor(seen, data, currentProject());
      seen = needKeys(data);
      for (const fn of watchers) fn(data);
      if (news) toast(news.text, "ok", news.href ? { label: "Show", onClick: () => { location.hash = news.href; } } : undefined, news.stay ? 30_000 : 0);
    } while (again);
  })();
  try {
    await running;
  } finally {
    running = null;
  }
}

// refreshNeeds: read the needs again now. Called on the app stream's "projects" event (any project's tasks, questions or
// requests changed; coalesced to one per project per second by the server) and by the project page when its own Needs you
// count changes. Calls during a read coalesce (load).
let soon = null;
export function refreshNeeds() {
  if (soon) return;
  soon = setTimeout(() => { soon = null; load(); }, 150);
}

// watchNeeds: fn gets the data now (null before the first read) and after each read. -> stop().
export function watchNeeds(fn) {
  watchers.add(fn);
  fn(data);
  return () => watchers.delete(fn);
}

// started once from app.js
export function initNeeds() {
  load();
  setInterval(() => { if (!document.hidden) load(); }, REFRESH_MS); // a hidden page catches up on visibilitychange
  window.addEventListener("focus", load);
  document.addEventListener("visibilitychange", () => { if (!document.hidden) load(); });
}
