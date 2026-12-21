// Pure helpers for the machines (other computers' HobStack through an SSH tunnel): machines.js draws them.

// stateText: the short status of a machine, as shown beside its name.
export function stateText(m) {
  switch (m.state) {
    case "connected": return m.version ? `Connected · ${m.version}` : "Connected";
    case "connecting": return "Connecting…";
    case "noapp": return "HobStack is not running there";
    case "failed": return "Failed";
    default: return "Not connected";
  }
}

// dotClass: the color of the status dot (teal = connected, amber = working on it / tunnel without app, red = failed).
export function dotClass(state) {
  return { connected: "ok", connecting: "wait", noapp: "wait", failed: "bad" }[state] || "off";
}

// actions: which buttons a machine's row offers, in order.
export function actions(m) {
  const out = [];
  if (m.state === "connected") out.push("open");
  if (m.state === "noapp") out.push("start");
  if (m.state === "off") out.push("connect");
  else out.push("disconnect");
  if (m.state === "failed") out.push("retry");
  return out;
}

// checkInput: the problems the server would refuse, caught before sending (one message, "" = fine).
export function checkInput({ name, target, remotePort }) {
  const bad = [];
  const n = (name || "").trim();
  const t = (target || "").trim();
  if (!n || [...n].length > 40) bad.push("Name: 1-40 characters");
  if (!t || t.length > 200) bad.push("SSH target: 1-200 characters");
  else if (t.startsWith("-")) bad.push('SSH target: cannot start with "-"');
  else if (/[\s"'`$;|&<>\\]/.test(t)) bad.push("SSH target: user@host or a Host from ~/.ssh/config, without spaces or quotes");
  if (remotePort !== "" && remotePort != null) {
    const p = Number(remotePort);
    if (!Number.isInteger(p) || p < 1 || p > 65535) bad.push("Remote port: 1-65535");
  }
  return bad.join("; ");
}

// remoteProjects: the projects of every connected machine (GET /api/machines/projects), each marked with
// p.remote = {machineId, machine, url}. The avatar is dropped: its file lives on the other machine.
export function remoteProjects(listings) {
  const out = [];
  for (const l of listings || []) {
    if (!Array.isArray(l.data) || !l.machine?.url) continue;
    for (const p of l.data) {
      out.push({ ...p, avatar: "", favorite: false,
        remote: { machineId: l.machine.id, machine: l.machine.name, url: l.machine.url } });
    }
  }
  return out;
}

// unreachable: the machines whose projects are missing, with why (one line each).
export function unreachable(listings) {
  return (listings || []).filter((l) => !Array.isArray(l.data))
    .map((l) => ({ id: l.machine.id, name: l.machine.name, why: l.error || stateText(l.machine) }));
}

// projectHref: where a project opens: here (#/p/<id>) or the machine's own UI through its tunnel.
export function projectHref(p) {
  return p.remote ? `${p.remote.url}#/p/${p.id}` : `#/p/${p.id}`;
}

export const HERE = "here"; // the "This computer" filter; "" = all; otherwise a machine id

// whereMatches: the location filter of the Projects page.
export function whereMatches(p, where) {
  if (!where) return true;
  if (where === HERE) return !p.remote;
  return p.remote?.machineId === where;
}

// whereOptions: [value, label, count] for the location filter: All, This computer, then each machine with projects.
export function whereOptions(projects) {
  const machines = new Map();
  for (const p of projects) if (p.remote) {
    const m = machines.get(p.remote.machineId) || { name: p.remote.machine, n: 0 };
    m.n++;
    machines.set(p.remote.machineId, m);
  }
  return [["", "All", projects.length], [HERE, "This computer", projects.filter((p) => !p.remote).length],
    ...[...machines].map(([id, m]) => [id, m.name, m.n])];
}
