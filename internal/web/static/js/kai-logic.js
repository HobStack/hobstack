// kai-logic.js: the pure part of the work column on Kai's page (kai.js): the sections and rows made from GET /api/work and
// what waits on the user (needs.js: this computer's GET /api/needs plus the other machines'). No DOM; tested in scripts/jstest/kai.test.mjs.
import { needRows, projectLink } from "./needs-logic.js";

export const ROWS_SHOWN = 20; // a section's rows before "Show all"

// SECTIONS: [key, label, starts folded]
const SECTIONS = [["needs", "Needs you", false], ["queued", "Queued", true], ["in_progress", "In progress", false],
  ["review", "Review", false], ["done", "Done", true]];

// workSections: -> [{key, label, folded, rows}]. A Needs you row is {key, project, text, href}, an agent at work
// with no task {key, project, chat, text} (in In progress), the others {key, project,
// task, href}. projectId 0 = every project. A blocked task that already waits in Needs you is not repeated.
// follows: what Kai follows (GET /api/assistant): the section Following, only while there is something in it. ideas: its open
// suggestions, the same way, {key, batch, text, project or null}.
export function workSections(work, needs, projectId, follows = [], ideas = []) {
  const wanted = (id) => !projectId || id === projectId;
  const projects = new Map((work?.projects || []).map((p) => [p.id, p]));
  const rows = { needs: [], in_progress: [], review: [], queued: [], done: [] };
  const waiting = new Set(); // the tasks' windows that Needs you opens
  for (const p of needs?.projects || []) {
    if (p.remote || !wanted(p.id)) continue;
    for (const r of needRows(p)) {
      const href = r.href || `#/p/${p.id}/chat` + (r.lead ? `/${r.lead}` : ""); // no task: answered above the chat's field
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
  // what waits on the user comes first in its section, and gives the section its color (yours = how many)
  const out = SECTIONS.map(([key, label, folded]) => {
    const mine = rows[key].filter((r) => r.task && onUser(r.task)), rest = rows[key].filter((r) => !r.task || !onUser(r.task));
    return { key, label, folded, rows: [...mine, ...rest], yours: key === "needs" ? rows[key].length : mine.length };
  });
  const mine = follows.filter((f) => (f.machineId ? !projectId : wanted(f.projectId))).map((f) => (f.machineId ? {
    key: "f" + f.id, id: f.id, text: f.title, state: f.state, project: { id: f.projectId, name: f.project, avatar: "" }, machine: f.machine,
    href: `#/m/${f.machineId}/p/${f.projectId}` + (f.taskId ? `/tasks/${f.taskId}` : `/chat/${f.agentId}`), agentId: 0 } : {
    key: "f" + f.id, id: f.id, text: f.title, state: f.state, project: projects.get(f.projectId) || { id: f.projectId, name: "", avatar: "" },
    href: `#/p/${f.projectId}` + (f.taskId ? `/tasks/${f.taskId}` : ""), agentId: f.taskId ? 0 : f.agentId || 0 }));
  if (mine.length) out.splice(1, 0, { key: "following", label: "Following", folded: false, rows: mine });
  const waits = ideas.filter((b) => !b.projectId || wanted(b.projectId)).map((b) => ({ key: "i" + b.id, batch: b, text: b.title,
    project: b.projectId ? projects.get(b.projectId) || { id: b.projectId, name: b.projectName || "", avatar: "" } : null }));
  if (waits.length) out.splice(1, 0, { key: "ideas", label: "Suggestions", folded: false, rows: waits });
  return out;
}

// onUser: the task itself waits on the user: their decision in Review, or their OK before it starts
export const onUser = (t) => !!(t.yours || t.held);

// waitingRows: all that waits on the user, once each: what is in Needs you, then the tasks to decide and to approve.
// Every question counts, also several on one task, so the number is the one in Needs you; a task already there is not repeated.
// skip = the keys of rows the page shows by itself. line = what the line above the field says, wait = needs | decision | OK.
export function waitingRows(work, needs, projectId, skip = new Set()) {
  const inNeeds = new Set(), out = [];
  for (const x of workSections(work, needs, projectId)) {
    for (const r of x.rows) {
      if (x.key !== "needs" && !(r.task && onUser(r.task))) continue;
      if (skip.has(r.key) || (r.task && inNeeds.has(r.href))) continue;
      if (!r.task) inNeeds.add(r.href);
      const wait = !r.task ? "needs" : r.task.yours ? "decision" : "OK";
      out.push({ key: r.key, project: r.project, href: r.href, wait, line: r.task ? `${r.task.ref} waits for your ${wait}: ${r.task.title}` : r.text });
    }
  }
  const order = ["needs", "decision", "OK"];
  return out.sort((a, b) => order.indexOf(a.wait) - order.indexOf(b.wait));
}

// waitBarView: the rows not put away (away = their keys) and the title over several: how many in Needs you, how many tasks elsewhere
export function waitBarView(rows, away) {
  const left = rows.filter((r) => !away.includes(r.key));
  const n = (wait) => left.filter((r) => r.wait === wait).length;
  const tasks = (wait) => n(wait) && `${n(wait)} ${n(wait) === 1 ? "task waits" : "tasks wait"} for your ${wait}`;
  const title = [n("needs") && `${n("needs")} ${n("needs") === 1 ? "thing needs" : "things need"} you`, tasks("decision"), tasks("OK")].filter(Boolean).join(" · ");
  return { rows: left, title };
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

// kaiIdeaOf: the suggestion the page's address opens (#/kai/ideas/<id>, from the desktop icon); 0 = none
export function kaiIdeaOf(hash) { return Number(/^#\/kai\/ideas\/(\d+)\/?$/.exec(hash || "")?.[1] || 0); }

// SETTINGS_TABS: the tabs of the assistant's settings, #/kai/settings/<tab>
export const SETTINGS_TABS = [["persona", "Persona"], ["behavior", "Behavior"], ["about", "About you"], ["tools", "Skills & MCP"], ["model", "Model"], ["display", "Display"]];

// kaiSettingsOf: the tab of the assistant's settings the page's address asks for ("" = none; no or an unknown tab = the first)
export function kaiSettingsOf(hash) {
  const m = /^#\/kai\/settings(?:\/([a-z]+))?\/?$/.exec(hash || "");
  return !m ? "" : SETTINGS_TABS.some(([key]) => key === m[1]) ? m[1] : SETTINGS_TABS[0][0];
}

// followTone: the color of a follow's state
export function followTone(state) {
  if (state === "blocked") return "bad";
  if (/^(in review|waiting for Start team|waits for your OK|paused|not connected)$/.test(state)) return "wait";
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
  if (t.group === "review") return t.yours ? { text: "waits for your decision", tone: "wait" } : { text: "in review", tone: "off" };
  if (t.group === "done") return { text: "done", tone: "done" };
  if (t.held) return { text: "waits for your OK", tone: "wait" };
  if (t.after?.length) return { text: `after ${t.after.join(", ")}`, tone: "off" };
  return { text: "queued", tone: "off" };
}

// remoteNeeds: the other machines' projects with something waiting: { href, name, machine, n } (each opens its page here)
export function remoteNeeds(needs) {
  return (needs?.projects || []).filter((p) => p.remote && p.needs).map((p) => ({ href: projectLink(p), name: p.name, machine: p.remote.machine, n: p.needs }));
}
