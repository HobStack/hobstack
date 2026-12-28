// lead-logic.js: the pure rules of the assistant layout (spec docs/superpowers/specs/2026-12-28-hobstack-assistant-layout-design.md):
// who leads a project, the leads' tabs and where an address opens. No DOM; tested in scripts/jstest/lead.test.mjs.
// project = a card of GET /api/projects ({id, name, team: [{id, name, isRoot}]}).

// leadsOf: the agents that answer to the user
export function leadsOf(project) { return (project?.team || []).filter((a) => a.isRoot); }

// leadFor: the wanted agent when it is a lead, else the project's first lead; null = the project has none
export function leadFor(project, wanted) {
  const leads = leadsOf(project);
  return leads.find((a) => a.id === wanted) || leads[0] || null;
}

// A lead's tab is "<project>/<agent>"; a project with no lead keeps its number, another machine's project "<machine>:<id>".
export function leadTabId(pid, agentId) { return `${pid}/${agentId}`; }
export function parseLeadTab(id) {
  const m = /^(\d+)\/(\d+)$/.exec(String(id ?? ""));
  return m ? { pid: Number(m[1]), agentId: Number(m[2]) } : null;
}

// leadTabs: the tabs with their leads as they are now: a project's tab becomes its lead's, a lead that is gone becomes the
// current one, a project left without leads becomes the project. A project missing from the list keeps its tab as it is.
export function leadTabs(ids, projects) {
  const byId = new Map((projects || []).map((p) => [p.id, p]));
  return [...new Set(ids.map((id) => {
    const t = parseLeadTab(id);
    const p = byId.get(t ? t.pid : id);
    if (!p) return id;
    const lead = leadFor(p, t?.agentId);
    return lead ? leadTabId(p.id, lead.id) : p.id;
  }))];
}

// leadAddress: where an address really opens: "" = where it says, null = the projects' list is needed first. prev = the address
// before it, last = {project: the lead last talked to}.
// - assistant layout: a project opens on its lead's chat, and a task over that chat, unless the project's own board was open;
// - any layout: from an agent's chat page a task opens over it.
export function leadAddress(hash, prev, { assistant, projects, last = {} }) {
  const m = /^#\/p\/(\d+)(?:\/(chat)|\/tasks\/(\d+))?\/?$/.exec(hash || "");
  if (!m) return "";
  const pid = Number(m[1]), task = m[3];
  const open = /^#\/p\/(\d+)\/chat\/(\d+)/.exec(prev || "");
  if (task && open && Number(open[1]) === pid) return `#/p/${pid}/chat/${open[2]}?task=${task}`;
  if (!assistant && !m[2]) return "";
  if (task && new RegExp(`^#/p/${pid}/tasks(/|$)`).test(prev || "")) return "";
  const p = (projects || []).find((x) => x.id === pid);
  if (!p) return null;
  const lead = leadFor(p, last[pid]);
  if (!lead) return task ? "" : `#/p/${pid}/tasks`;
  return `#/p/${pid}/chat/${lead.id}` + (task ? `?task=${task}` : "");
}

// plusChoices: the rows of "+": every lead with its project under the name, the recently opened projects first
export function plusChoices(projects, recent = []) {
  const place = (p) => { const i = recent.indexOf(p.id); return i < 0 ? recent.length : i; };
  return [...(projects || [])].sort((a, b) => place(a) - place(b)).flatMap((p) => {
    const leads = leadsOf(p);
    return leads.length ? leads.map((a) => ({ id: leadTabId(p.id, a.id), name: a.name, role: p.name, project: p, avatar: a.avatar }))
      : [{ id: p.id, name: p.name, role: "no lead", project: p }];
  });
}

// homeHash: the page HobStack opens on
export function homeHash(assistant) { return assistant ? "#/kai" : "#/"; }

// currentLeadTab: the tab of the project page at hash: the agent in the address, else the lead last talked to there, else the
// first lead. Before the list is read (a reload) one of the project's open tabs (ids) stands for it, so no tab is added twice.
export function currentLeadTab(hash, projects, last = {}, ids = []) {
  const m = /^#\/p\/(\d+)(?:\/chat\/(\d+))?/.exec(hash || "");
  if (!m) return null;
  const pid = Number(m[1]), at = Number(m[2]) || 0;
  const p = (projects || []).find((x) => x.id === pid);
  if (p) {
    const lead = leadsOf(p).find((a) => a.id === at) || leadFor(p, last[pid]);
    return lead ? leadTabId(pid, lead.id) : pid;
  }
  const open = ids.filter((id) => parseLeadTab(id)?.pid === pid);
  return [at, last[pid]].map((a) => leadTabId(pid, a)).find((id) => open.includes(id)) || open[0] || pid;
}
