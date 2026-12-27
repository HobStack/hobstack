// Pure helpers for Settings → Providers.

export const CATALOG_ORDER = ["xai", "openai", "anthropic", "google", "openrouter", "deepseek", "ollama"];

export function providerKind(p) {
  if (!p) return "key";
  if (p.id === "ollama" || p.needsUrl) return p.id === "custom" || p.custom ? "custom" : "url";
  return "key";
}

export function canConnect(kind, form) {
  const key = (form.key || "").trim();
  const url = (form.baseUrl || "").trim();
  if (kind === "key") return key.length > 0;
  if (kind === "url") return true; // Ollama can use the default local URL
  const id = (form.id || "").trim();
  const model = (form.model || "").trim();
  return /^[a-z][a-z0-9-]{0,39}$/.test(id) && url.length > 0 && model.length > 0;
}

export function connectedLabel(p) {
  if (!p || !p.connected) return "Not connected";
  return p.label ? `Connected · ${p.label}` : "Connected";
}
