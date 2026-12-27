// Pure helpers for the OpenCode model picker (tested without the DOM).

export const CUSTOM_MODEL = "__custom__";

export function modelId(m) {
  return typeof m === "string" ? m : (m && m.id) || "";
}

export function modelProvider(m) {
  if (m && typeof m === "object" && m.provider) return m.provider;
  const id = modelId(m);
  const i = id.indexOf("/");
  return i > 0 ? id.slice(0, i) : "other";
}

// groupModels: providers in first-seen order, duplicate ids dropped.
export function groupModels(models) {
  const groups = [];
  const index = new Map();
  for (const m of models || []) {
    const id = modelId(m);
    if (!id) continue;
    const provider = modelProvider(m);
    let g = index.get(provider);
    if (!g) {
      g = { provider, models: [] };
      index.set(provider, g);
      groups.push(g);
    }
    if (!g.models.includes(id)) g.models.push(id);
  }
  return groups;
}

// pickerChoice: the select value for a saved model. Unknown ids use Custom.
export function pickerChoice(models, current) {
  const ids = (models || []).map(modelId).filter(Boolean);
  if (current && ids.includes(current)) return current;
  if (current) return CUSTOM_MODEL;
  return ids[0] || CUSTOM_MODEL;
}

export function resolvedModel(choice, custom) {
  if (choice === CUSTOM_MODEL) return (custom || "").trim();
  return choice || "";
}
