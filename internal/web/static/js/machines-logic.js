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
