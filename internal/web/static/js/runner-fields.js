import { el } from "./ui.js";

// runnerSelect: Claude Code / OpenCode, plus "" = inherit when inheritLabel is set.
export function runnerSelect(runners, current, inheritLabel) {
  const opts = [];
  if (inheritLabel) opts.push(el("option", { value: "" }, inheritLabel));
  for (const r of runners || []) {
    const label = r.installed === false ? `${r.name} (not installed)` : r.name;
    opts.push(el("option", { value: r.id }, label));
  }
  const sel = el("select", { "aria-label": "Runner" }, opts);
  sel.value = current || (inheritLabel ? "" : "claude");
  return sel;
}

// modelControl: Claude uses the grouped select; OpenCode uses a free-form provider/model field.
export function modelControl(info, runnerId, current) {
  const runners = info.runners || [];
  const oc = runnerId === "opencode" || (runners.find((r) => r.id === runnerId) || {}).freeformModel;
  if (oc) {
    return el("input", { type: "text", value: current || "", maxlength: 120, placeholder: "anthropic/claude-sonnet-5-5", "aria-label": "Model" });
  }
  const list = info.models || [];
  const group = (label, id) => el("optgroup", { label },
    list.filter((m) => m.group === id).map((m) => el("option", { value: m.id }, m.label)));
  const known = list.some((m) => m.id === current);
  const sel = el("select", { "aria-label": "Model" },
    !known && current && el("option", { value: current }, current + " (no longer listed)"),
    group("Always latest", "latest"),
    group("Pinned version", "pinned"));
  if (current) sel.value = current;
  return sel;
}

export function effectiveRunner(project, agent) {
  return (agent && agent.runnerId) || project?.runnerId || "claude";
}
