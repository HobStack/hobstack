// setup-start-logic.js: the pure part of New project's first step (setup.js). No DOM; tested in scripts/jstest/setup-start.test.mjs.

// repoName: the folder name a repository gets, from what is typed so far; "" = not there yet (devstate.RepoURL decides on the server)
export function repoName(typed) {
  const t = String(typed || "").trim().replace(/\/+$/, "");
  const m = /^[\w.-]+\/([\w.-]+)$/.exec(t) || /^\w+:\/\/[^\s/]+\/(?:\S*\/)?([^\s/]+)$/.exec(t) || /^[\w.-]+@[\w.-]+:(?:\S*\/)?([^\s/]+)$/.exec(t);
  const name = m ? m[1].replace(/\.git$/, "") : "";
  return /^\.*$/.test(name) ? "" : name;
}

// joinPath: a folder inside dir, with that computer's own separator
export function joinPath(dir, name) {
  const sep = dir.includes("\\") ? "\\" : "/";
  return dir.replace(/[\\/]+$/, "") + sep + name;
}

// cloneText: git's progress line in words
export function cloneText(line) {
  const pct = /(\d+)%/.exec(line || "")?.[1];
  if (/^(remote: |Receiving)/.test(line || "")) return /Receiving/.test(line) ? `Downloading the repository… ${pct}%` : "The server prepares the repository…";
  if (/^(Resolving|Updating|Filtering)/.test(line || "")) return "Unpacking the files…";
  return "Connecting…";
}

// foldersState: what the checks of the typed folders mean (checks: one {exists, empty} per filled field, null = not known yet).
// empty = there is nothing to read in any of them, so the description is needed
export function foldersState(checks) {
  return { any: checks.length > 0, empty: checks.length > 0 && checks.every((c) => c?.exists && c.empty) };
}
