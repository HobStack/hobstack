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
// "pair" (Set up access) shows when sign-in fails or the key was set up for another port; "start" signs in with
// the user's own SSH keys (HobStack's key only opens the tunnel); refused without them, with the reason.
export function actions(m) {
  const out = [];
  if (m.state === "connected") out.push("open");
  if (m.state === "noapp") out.push("start");
  if (m.state === "failed" || m.rePair) out.push("pair");
  if (m.state === "off") out.push("connect");
  else out.push("disconnect");
  if (m.state === "failed") out.push("retry");
  return out;
}

// sshTargets: what to type on another computer to reach this one: user@address, the local network first.
export function sshTargets(here) {
  if (!here?.user) return [];
  return (here.addresses || []).map((a) => ({ target: `${here.user}@${a.ip}`, label: a.label }));
}

// hereText: the state line of "Let other computers connect".
export function hereText(here) {
  if (!here) return "";
  if (here.enabling) return `Turning SSH on… ${here.step || "answer the system's prompt"}.`;
  if (here.disabling) return `Turning SSH off… ${here.step || "answer the system's prompt"}.`;
  if (here.listening) return "SSH is on: other computers can open this HobStack with their key.";
  return "SSH is off: other computers cannot reach this HobStack.";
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

// projectHref: where a project opens: #/p/<id> here, #/m/<machine>/p/<id> for another machine's (its page in a tab here).
export function projectHref(p) {
  return p.remote ? `#/m/${p.remote.machineId}/p/${p.id}` : `#/p/${p.id}`;
}

export const HERE = "here"; // the "This computer" filter; "" = all; otherwise a machine id

// whereMatches: the location filter of the Projects page.
export function whereMatches(p, where) {
  if (!where) return true;
  if (where === HERE) return !p.remote;
  return p.remote?.machineId === where;
}

// categoryOptions: [value, label, count] for the category filter of the projects in one location (whereMatches): all,
// then each category in it by name, "" (Uncategorized) last. [] when no project there has a category (no filter shown).
export function categoryOptions(projects, where, all) {
  const here = projects.filter((p) => whereMatches(p, where));
  if (!here.some((p) => p.category)) return [];
  const cats = [...new Set(here.map((p) => p.category || ""))]
    .sort((a, b) => (a === "") - (b === "") || a.localeCompare(b, undefined, { sensitivity: "base" }));
  const count = (c) => here.filter((p) => (p.category || "") === c).length;
  return [[all, "All", here.length], ...cats.map((c) => [c, c || "Uncategorized", count(c)])];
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

// ---- another machine's pages inside this UI (remote-view.js; the other side is embed.js) ----

// localRoute: this UI's address for a page of machine mid: "#/m/<mid>" + its own hash ("#/p/3/stats" -> "#/m/<mid>/p/3/stats").
export function localRoute(mid, remoteHash) {
  const h = String(remoteHash || "#/").replace(/^#\/?/, "");
  return `#/m/${mid}/${h}`.replace(/\/$/, "") || `#/m/${mid}`;
}

// parseRemoteRoute: "#/m/<mid>/p/3/stats" -> {mid, hash: "#/p/3/stats", pid: 3}; pid null off a project; null = not a machine route.
export function parseRemoteRoute(hash) {
  const m = /^#\/m\/([0-9a-f]+)(\/.*)?$/.exec(hash || "");
  if (!m) return null;
  const rest = m[2] || "/";
  const p = /^\/p\/(\d+)/.exec(rest);
  return { mid: m[1], hash: "#" + rest, pid: p ? Number(p[1]) : null };
}

// remoteTabId: the project tab of a remote project ("<mid>:<pid>"; this computer's tabs are plain numbers).
export function remoteTabId(mid, pid) { return `${mid}:${pid}`; }

// parseTabId: a tab id -> {mid, pid} for a remote one, null for this computer's.
export function parseTabId(id) {
  const m = /^([0-9a-f]+):(\d+)$/.exec(typeof id === "string" ? id : "");
  return m ? { mid: m[1], pid: Number(m[2]) } : null;
}

// embedURL: the address of the machine's page inside the frame (?embed=1: no first row, the route reported to the parent).
export function embedURL(machineURL, remoteHash) {
  return machineURL.replace(/\/?$/, "/") + "?embed=1" + (remoteHash || "#/");
}

// embedMessage: a message from the frame, accepted only from the machine's own origin and as the expected shape.
export function embedMessage(data, origin, machineURL) {
  if (!machineURL || origin !== new URL(machineURL).origin) return null;
  if (!data || data.type !== "hobstack-embed" || typeof data.hash !== "string" || !data.hash.startsWith("#")) return null;
  return { hash: data.hash.slice(0, 2000), title: typeof data.title === "string" ? data.title.slice(0, 200) : "" };
}
