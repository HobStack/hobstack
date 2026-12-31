// needs-logic.js: the pure part of needs.js: the rows of GET /api/needs, one line each, and the toast for what is new between
// two reads. No DOM; tested in scripts/jstest/needs.test.mjs.
// The row keys are the ones notify_source.go uses (q:, s:, a:, r:, w:, m:, mod:, l:, f:, c:, u:), the texts the same short lines.

import { resetText } from "./usage-logic.js";

// clip: one line, at most n characters, with "…"
function clip(s, n) {
  const t = String(s || "").split(/\s+/).filter(Boolean).join(" ");
  return t.length <= n ? t : t.slice(0, n - 1).trimEnd() + "…";
}

// plain: a question's text without its markdown marks, for a line that is not drawn as markdown (the same as plainLine in notify_source.go)
function plain(s) {
  return String(s || "").replace(/^\s*(?:#{1,6}|>|[-*+])\s+/gm, " ").replace(/\[([^\]\n]+)\]\([^)\s]+\)/g, "$1").replace(/\*\*|`/g, "");
}

// accessText: the same line as notify_source.go
function accessText(r) {
  const name = r.agentName || "An agent";
  if (r.kind === "mcp_auth" && r.server) return `${r.server} needs you to sign in`;
  if (r.skill) return `${name} wanted the skill "${r.skill}"`;
  if (r.kind === "blocked") return `${name} can't go on without ${clip(r.prefix, 60)} (blocked)`;
  if (r.kind === "danger") return `${name} wants your OK: ${clip(r.effect || r.danger, 90)}`;
  if (r.prefix) return `${name} wants to run ${clip(r.prefix, 60)}`;
  return `${name} was denied ${r.tool || "a tool"}`;
}

// stuckLine: what does not move, in words. The same in web/notify_source.go.
export const stuckLine = (s) => s.kind === "decision" ? `${s.agentName} has not decided on ${s.ref} yet` : `Nobody is working on ${s.ref}`;

// needRows: one project's rows, in the board's order: account, usage limit, questions, fill-ins, stuck, access, agent
// requests, MCP, hooks, mods, work, Library. Each row: { key, text, href? } (href: the task's window for a row about a task;
// the others are settled in Needs you on the board, or at the end of the project's chat; lead = the root lead that asks, when one does).
// proposalKey: a Library proposal, or a published tool's new version that waits (as in notify_source.go)
export const proposalKey = (it) => it.update ? `lu:${it.update.id}` : `l:${it.id}`;

export function needRows(p) {
  const names = new Map((p.agents || []).map((a) => [a.id, a.name]));
  const who = (id) => names.get(id) || "An agent";
  const rows = [];
  const leads = new Set((p.agents || []).filter((a) => a.isRoot).map((a) => a.id));
  const add = (key, text, taskId = 0, agentId = 0) => rows.push({ key, text, ...(taskId ? { href: `#/p/${p.id}/tasks/${taskId}` } : leads.has(agentId) ? { lead: agentId } : {}) });
  if (p.accountError) add(`c:${p.id}`, `Claude account ${p.accountName || "Default"} failed`);
  if (p.usage?.waiting) {
    const when = resetText(p.usage.until);
    add(`u:${p.id}`, `Claude usage limit on ${p.usage.accountName}${when ? ` · resets ${when}` : ""}`);
  }
  for (const q of p.questions || []) add(`q:${q.id}`, `${who(q.agentId)} asks: ${clip(plain(q.text), 140)}`, q.taskId, q.agentId);
  for (const f of p.fillIns || []) add(`f:${f.taskId}`, `T-${f.number} has steps for you`, f.taskId);
  for (const s of p.stuck || []) add(`s:${s.taskId}`, stuckLine(s), s.taskId);
  for (const r of p.access || []) add(`a:${r.id}`, accessText(r), r.taskId, r.agentId);
  for (const r of p.agentRequests || []) add(`r:${r.id}`, `${r.leadName || who(r.leadId)} wants to add ${r.spec?.name || "an agent"}`, 0, r.leadId);
  for (const r of p.mcpRequests || []) add(`m:${r.id}`, `${r.agentName || "An agent"} wants the MCP server ${r.name}`, 0, r.agentId);
  for (const r of p.hookRequests || []) add(`hk:${r.id}`, `${r.agentName || who(r.agentId)} wants ${r.hookId ? "to change the hook" : "a hook:"} ${r.name}`, 0, r.agentId);
  for (const r of p.modRequests || []) add(`mod:${r.id}`, `${r.agentName || "An agent"} proposed the mod ${r.name}`, 0, r.agentId);
  for (const r of p.workRequests || []) add(`w:${r.id}`, `${r.fromProject || "A linked project"} asks for work: ${clip(r.title, 100)}`);
  for (const it of p.libraryProposals || []) add(proposalKey(it), `${it.madeBy || "An agent"} ${it.update ? "made a new version of" : "proposed"} ${it.name}${it.update ? "" : " for the Library"}`);
  for (const c of p.longCommands || []) add(`lc:${c.id}`, `${c.ref}: ${c.label} has been running for hours`, c.taskId);
  for (const n of p.notices || []) if (!n.message) rows.push({ key: `n:${n.id}`, text: `${n.agentName}: ${n.text}`, href: `#/p/${p.id}/chat/${n.agentId}`, notice: n.agentId });
  return rows;
}

// needKeys: the keys of every row, by project uid (or id)
export function needKeys(resp) {
  return new Map((resp?.projects || []).map((p) => [p.uid ?? p.id, new Set(needRows(p).map((r) => r.key))]));
}

// waitingProjects: the projects with something waiting, as the tabs know them: [{ id, keys }], id = the project's number, or
// "<machine>:<number>" for another machine's; agentId = the lead that told the user something. A lead's unread message is no Needs you
// row, but its tab shows.
export function waitingProjects(resp) {
  return (resp?.projects || []).map((p) => {
    const rows = needRows(p), told = !p.remote && rows.find((r) => r.notice);
    const unread = (p.notices || []).filter((n) => n.message), from = told ? told.notice : !p.remote && unread[0]?.agentId;
    return { id: p.remote ? p.uid : p.id, keys: [...rows.map((r) => r.key), ...unread.map((n) => `n:${n.id}`)], ...(from ? { agentId: from } : {}) };
  }).filter((w) => w.keys.length);
}

// toastFor: the toast for the rows that were not there at the previous read (prev = needKeys of it; null = the first read,
// when everything counts as seen), only in projects other than the one on screen (currentPid), except what a lead was asked to tell (never sent while its chat is read): { text, href? }, null = no toast.
export function toastFor(prev, resp, currentPid) {
  if (!prev) return null;
  const fresh = []; // [{ project, rows }]
  for (const p of resp?.projects || []) {
    const here = !p.remote && p.id === currentPid;
    const seen = prev.get(p.uid ?? p.id) || new Set();
    const rows = needRows(p).filter((r) => !seen.has(r.key) && (!here || r.notice));
    if (rows.length) fresh.push({ project: p, rows });
  }
  if (!fresh.length) return null;
  const told = fresh.flatMap(({ project, rows }) => rows.filter((r) => r.notice).map((r) => ({ project, r })));
  if (told.length) { // a lead was asked to tell: its words come first
    const { project, r } = told[0], more = told.length > 1 ? ` (+${told.length - 1} more)` : "";
    return { text: `${project.name} · ${r.text}${more}`, href: project.remote ? projectLink(project) : r.href, stay: true };
  }
  if (fresh.length > 1) return { text: `${fresh.length} projects need you` };
  const { project, rows } = fresh[0];
  const name = project.remote ? `${project.name} (${project.remote.machine})` : project.name;
  return { text: rows.length === 1 ? `${name}: ${rows[0].text}` : `${name}: ${rows.length} new items`, href: projectLink(project) };
}

// mergeRemote: this computer's GET /api/needs plus every machine's (GET /api/machines/needs: [{machine, data}]).
// A remote project gets remote = {machineId, machine, url} and uid "<machine id>:<project id>" (project ids repeat
// between machines).
export function mergeRemote(local, listings) {
  const projects = (local?.projects || []).map((p) => ({ ...p, uid: String(p.id) }));
  let total = local?.total || 0;
  for (const l of listings || []) {
    const d = l.data;
    if (!d || !Array.isArray(d.projects) || !l.machine?.url) continue;
    total += d.total || 0;
    for (const p of d.projects) {
      projects.push({ ...p, avatar: "", uid: `${l.machine.id}:${p.id}`,
        remote: { machineId: l.machine.id, machine: l.machine.name, url: l.machine.url } });
    }
  }
  return { total, projects };
}

// projectLink: the project (#/p/<id>: its lead's chat or its board, as the user works; both show what waits), or #/m/<machine>/p/<id> (the machine's page in a tab here).
export function projectLink(p) {
  return p.remote ? `#/m/${p.remote.machineId}/p/${p.id}` : `#/p/${p.id}`;
}

// chatNeeds: what waits in the project (GET /api/projects/{id}) with no task of its own, answered at the end of a lead's chat:
// [{ need: the key of its row in Needs you, key: redrawn when it changes, kind, item }]. A lead's own request shows only in its chat,
// the rest (its team's, the project's) in every lead's.
export function chatNeeds(p, leadId) {
  const others = new Set((p.agents || []).filter((a) => a.isRoot && a.id !== leadId).map((a) => a.id));
  const out = [];
  const add = (kind, need, item, agentId, rev = "") => { if (!item.taskId && !others.has(agentId)) out.push({ need, key: need + rev, kind, item }); };
  if (p.accountError) add("account", `c:${p.id}`, p, 0, `:${p.accountName}:${p.accountError}:${p.paused}`);
  if (p.usage?.waiting) add("limit", `u:${p.id}`, p, 0, `:${JSON.stringify(p.usage)}`);
  for (const x of p.questions || []) add("question", `q:${x.id}`, x, x.agentId);
  for (const x of p.access || []) add("access", `a:${x.id}`, x, x.agentId, `:${x.count}`);
  for (const x of p.agentRequests || []) add("agent", `r:${x.id}`, { ...x, taskId: null }, x.leadId);
  for (const x of p.mcpRequests || []) add("mcp", `m:${x.id}`, { ...x, taskId: null }, x.agentId);
  for (const x of p.hookRequests || []) add("hook", `hk:${x.id}`, { ...x, taskId: null }, x.agentId);
  for (const x of p.modRequests || []) add("mod", `mod:${x.id}`, { ...x, taskId: null }, x.agentId, `:${x.version}`);
  for (const x of p.workRequests || []) add("work", `w:${x.id}`, { ...x, taskId: null }, 0);
  for (const x of p.libraryProposals || []) add("library", proposalKey(x), { ...x, taskId: null }, x.madeByAgentId);
  return out;
}
