// kai-logic.js: the pure part of the work column on Kai's page (kai.js): the sections and rows made from GET /api/work and
// what waits on the user (needs.js: this computer's GET /api/needs plus the other machines'). No DOM; tested in scripts/jstest/kai.test.mjs.
import { needRows, projectLink } from "./needs-logic.js";

export const ROWS_SHOWN = 20; // a section's rows before "Show all"

// SECTIONS: [key, label, starts folded]
const SECTIONS = [["needs", "Needs you", false], ["in_progress", "In progress", false], ["review", "Review", false],
  ["queued", "Queued", true], ["done", "Done", true]];

// workSections: -> [{key, label, folded, rows}]. A Needs you row is {key, project, text, href}, an agent at work
// with no task {key, project, chat, text} (in In progress), the others {key, project,
// task, href}. projectId 0 = every project. A blocked task that already waits in Needs you is not repeated.
// follows: what Kai follows (GET /api/assistant): the section Following, only while there is something in it.
export function workSections(work, needs, projectId, follows = []) {
  const wanted = (id) => !projectId || id === projectId;
  const projects = new Map((work?.projects || []).map((p) => [p.id, p]));
  const rows = { needs: [], in_progress: [], review: [], queued: [], done: [] };
  const waiting = new Set(); // the tasks' windows that Needs you opens
  for (const p of needs?.projects || []) {
    if (p.remote || !wanted(p.id)) continue;
    for (const r of needRows(p)) {
      const href = r.href || `#/p/${p.id}/tasks`; // no task: answered on the board, in Needs you
      waiting.add(href);
      rows.needs.push({ key: `${p.id}/${r.key}`, project: p, text: r.text, href });
    }
  }
  for (const c of work?.chats || []) { // at work on a message, with no task: first, it is what happens right now
    if (wanted(c.projectId)) rows.in_progress.push({ key: "c" + c.agentId, project: projects.get(c.projectId) || { id: c.projectId, name: "", avatar: "" }, chat: c, text: c.text || "Reads its messages" });
  }
  for (const t of work?.tasks || []) {
    if (!wanted(t.projectId) || !rows[t.group]) continue;
    const href = `#/p/${t.projectId}/tasks/${t.id}`;
    if (t.status === "blocked" && waiting.has(href)) continue;
    rows[t.group].push({ key: "t" + t.id, project: projects.get(t.projectId) || { id: t.projectId, name: "", avatar: "" }, task: t, href });
  }
  const out = SECTIONS.map(([key, label, folded]) => ({ key, label, folded, rows: rows[key] }));
  const mine = follows.filter((f) => wanted(f.projectId)).map((f) => ({
    key: "f" + f.id, id: f.id, text: f.title, state: f.state, project: projects.get(f.projectId) || { id: f.projectId, name: "", avatar: "" },
    href: `#/p/${f.projectId}` + (f.taskId ? `/tasks/${f.taskId}` : ""), agentId: f.taskId ? 0 : f.agentId || 0 }));
  if (mine.length) out.splice(1, 0, { key: "following", label: "Following", folded: false, rows: mine });
  return out;
}

// taskOverKai: the address that opens a task's window over Kai's page, from the task's own address; "" = not a task's
export function taskOverKai(href) {
  const m = /^#\/p\/(\d+)\/tasks\/(\d+)\/?$/.exec(href || "");
  return m ? `#/kai/p/${m[1]}/tasks/${m[2]}` : "";
}

// kaiTaskOf: the task open over Kai's page, from the page's address; null = none
export function kaiTaskOf(hash) {
  const m = /^#\/kai\/p\/(\d+)\/tasks\/(\d+)\/?$/.exec(hash || "");
  return m ? { projectId: Number(m[1]), taskId: Number(m[2]) } : null;
}

// followTone: the color of a follow's state
export function followTone(state) {
  if (state === "blocked") return "bad";
  if (/^(in review|waiting for Start team|waits for your OK|paused)$/.test(state)) return "wait";
  if (state === "queued") return "off";
  return "work";
}

// visibleRows: the rows to draw and how many "Show all" would add
export function visibleRows(section, showAll) {
  const rows = showAll ? section.rows : section.rows.slice(0, ROWS_SHOWN);
  return { rows, more: section.rows.length - rows.length };
}

// taskState: a task row's state line and its tone (a CSS class)
export function taskState(t) {
  if (t.status === "blocked") return { text: "blocked", tone: "bad" };
  if (t.group === "in_progress") return { text: t.stage || "in progress", tone: "work" };
  if (t.group === "review") return { text: "in review", tone: "wait" };
  if (t.group === "done") return { text: "done", tone: "done" };
  if (t.held) return { text: "waits for your OK", tone: "wait" };
  return { text: "queued", tone: "off" };
}

// remoteNeeds: the other machines' projects with something waiting: { href, name, machine, n } (each opens its page here)
export function remoteNeeds(needs) {
  return (needs?.projects || []).filter((p) => p.remote && p.needs).map((p) => ({ href: projectLink(p), name: p.name, machine: p.remote.machine, n: p.needs }));
}
