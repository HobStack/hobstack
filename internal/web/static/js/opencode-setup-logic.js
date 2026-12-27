// Pure helpers for the OpenCode install UI (tested without the DOM).

export function opencodeMissing(runners) {
  const r = (runners || []).find((x) => x.id === "opencode");
  return !!r && r.installed === false;
}

export function installLabel(install) {
  if (!install) return "Install OpenCode";
  if (install.running) return "Installing…";
  if (install.done) return "Try again";
  return "Install OpenCode";
}

export function installFailedHidden(status) {
  const inst = status && status.install;
  return !(inst && inst.done && !inst.error && status && !status.found);
}
