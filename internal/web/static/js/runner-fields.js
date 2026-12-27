import { el } from "./ui.js";
import { api } from "./api.js";
import { CUSTOM_MODEL, groupModels, pickerChoice, resolvedModel } from "./opencode-models-logic.js";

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

// modelControl: Claude uses the grouped select; OpenCode uses the machine's live model list.
export function modelControl(info, runnerId, current) {
  const runners = info.runners || [];
  const oc = runnerId === "opencode" || (runners.find((r) => r.id === runnerId) || {}).freeformModel;
  if (oc) return opencodeModelControl(info.opencodeModels || [], current);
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

function opencodeModelControl(initial, current) {
  let models = initial || [];
  let custom = current && pickerChoice(models, current) === CUSTOM_MODEL ? current : "";
  const sel = el("select", { "aria-label": "Model" });
  const input = el("input", { type: "text", maxlength: 120, placeholder: "provider/model", "aria-label": "Custom model" });
  const refresh = el("button", { type: "button", class: "btn small", "aria-label": "Refresh OpenCode models" }, "Refresh");
  const note = el("span", { class: "hint oc-model-note" });
  const wrap = el("div", { class: "oc-model" },
    el("div", { class: "oc-model-row" }, sel, refresh),
    input,
    note);

  const emit = () => {
    wrap.dispatchEvent(new Event("input", { bubbles: true }));
    wrap.dispatchEvent(new Event("change", { bubbles: true }));
  };

  function draw() {
    const choice = pickerChoice(models, wrap.value || current);
    const groups = groupModels(models);
    sel.replaceChildren(
      ...groups.map((g) => el("optgroup", { label: g.provider },
        g.models.map((id) => el("option", { value: id }, id)))),
      el("option", { value: CUSTOM_MODEL }, "Custom model…"));
    sel.value = choice === CUSTOM_MODEL || groups.length === 0 ? CUSTOM_MODEL : choice;
    if (sel.value === CUSTOM_MODEL && !custom) custom = current && pickerChoice(models, current) === CUSTOM_MODEL ? current : custom;
    input.value = custom;
    input.hidden = sel.value !== CUSTOM_MODEL;
  }

  Object.defineProperty(wrap, "value", {
    get() { return resolvedModel(sel.value, input.hidden ? "" : input.value); },
    set(v) {
      current = v || "";
      custom = current && pickerChoice(models, current) === CUSTOM_MODEL ? current : "";
      draw();
    },
  });

  sel.addEventListener("change", () => {
    if (sel.value === CUSTOM_MODEL) {
      input.hidden = false;
      input.focus();
    } else {
      input.hidden = true;
    }
    emit();
  });
  input.addEventListener("input", emit);

  async function load(force) {
    refresh.disabled = true;
    refresh.textContent = force ? "Refreshing…" : "Refresh";
    try {
      const res = await api(force ? "/api/opencode/models?refresh=1" : "/api/opencode/models");
      models = res.models || [];
      if (res.error && !models.length) note.textContent = res.error;
      else if (!models.length) note.textContent = "No models listed. Type a provider/model, or connect a provider in OpenCode and Refresh.";
      else note.textContent = "";
      const keep = wrap.value || current;
      current = keep;
      custom = keep && pickerChoice(models, keep) === CUSTOM_MODEL ? keep : "";
      draw();
    } catch (err) {
      if (err.status === 503) note.textContent = "";
      else note.textContent = err.message || "Could not list OpenCode models.";
      draw();
    }
    refresh.disabled = false;
    refresh.textContent = "Refresh";
  }

  refresh.addEventListener("click", () => load(true));
  draw();
  load(false);
  return wrap;
}

export function effectiveRunner(project, agent) {
  return (agent && agent.runnerId) || project?.runnerId || "claude";
}
