import { api } from "./api.js";
import { el, toast } from "./ui.js";
import { confirmDialog } from "./dialog.js";
import { mountInstall } from "./opencode-setup.js";
import { canConnect, connectedLabel, providerKind } from "./providers-logic.js";

// providersSettings: Settings → Providers. Connect OpenCode LLM providers without a terminal.
export function providersSettings() {
  const box = el("section", { class: "section set-section" });
  let data = null;
  let failed = "";
  let busy = "";
  let open = ""; // provider id whose form is open
  const installBox = el("div", { class: "oc-settings" });
  let installStarted = false;

  async function load() {
    try {
      data = await api("/api/opencode/providers");
      failed = "";
    } catch (err) {
      failed = err.message;
      data = null;
    }
    draw();
  }

  async function connect(id, body) {
    busy = id; draw();
    try {
      data = await api(`/api/opencode/providers/${id}/connect`, { method: "POST", body });
      open = "";
      toast("Provider connected. OpenCode models were refreshed.", "ok");
    } catch (err) { toast(err.message); }
    busy = "";
    draw();
  }

  async function disconnect(p) {
    if (!(await confirmDialog(`Disconnect ${p.name}?`, { ok: "Disconnect", danger: true }))) return;
    busy = p.id; draw();
    try {
      data = await api(`/api/opencode/providers/${p.id}/disconnect`, { method: "POST", body: {} });
      toast("Provider disconnected. OpenCode models were refreshed.", "ok");
    } catch (err) { toast(err.message); }
    busy = "";
    draw();
  }

  function form(p) {
    const kind = providerKind(p);
    const key = el("input", { type: "password", autocomplete: "off", spellcheck: "false", placeholder: "API key", "aria-label": `${p.name} API key` });
    const url = el("input", { type: "text", placeholder: p.id === "ollama" ? "http://127.0.0.1:11434/v1" : "https://llm.example/v1", "aria-label": "Base URL", value: p.baseUrl || "" });
    const id = el("input", { type: "text", placeholder: "acme", "aria-label": "Provider id" });
    const name = el("input", { type: "text", placeholder: "Acme", "aria-label": "Display name" });
    const model = el("input", { type: "text", placeholder: "qwen3-coder", "aria-label": "Model id" });
    const save = el("button", { type: "button", class: "btn small primary", disabled: !!busy, onclick: () => {
      const body = { key: key.value, baseUrl: url.value, name: name.value, model: model.value, id: id.value };
      if (!canConnect(kind, body)) { toast(kind === "key" ? "Paste an API key" : "Fill in the provider id, base URL and model"); return; }
      connect(kind === "custom" ? "custom" : p.id, body);
    } }, busy === p.id ? "Connecting…" : "Connect");
    const labeled = (label, input) => el("label", { class: "prov-field" }, el("span", {}, label), input);
    return el("div", { class: "prov-form" },
      kind === "custom" ? labeled("Provider id", id) : null,
      kind === "custom" ? labeled("Display name", name) : null,
      kind !== "key" ? labeled("Base URL", url) : null,
      kind !== "url" || p.id === "ollama" ? labeled("API key", key) : null,
      kind === "custom" ? labeled("Model id", model) : null,
      p.hint ? el("p", { class: "hint" }, p.hint) : null,
      el("div", { class: "upd-actions" }, save,
        el("button", { type: "button", class: "btn small", onclick: () => { open = ""; draw(); } }, "Cancel")));
  }

  function row(p) {
    return el("div", { class: "prov-row" },
      el("div", { class: "prov-main" },
        el("strong", {}, p.name),
        el("span", { class: "hint" }, connectedLabel(p)),
        p.baseUrl ? el("code", { class: "acct-hint" }, p.baseUrl) : null),
      el("div", { class: "prov-actions" },
        el("button", { type: "button", class: "btn small", disabled: !!busy, onclick: () => { open = open === p.id ? "" : p.id; draw(); } },
          p.connected ? "Replace" : "Connect"),
        p.connected ? el("button", { type: "button", class: "link-btn danger", disabled: !!busy, onclick: () => disconnect(p) }, "Disconnect") : null),
      open === p.id ? form(p) : null);
  }

  function draw() {
    if (failed) {
      box.replaceChildren(el("h2", {}, "Providers"), el("p", { class: "hint" }, failed));
      return;
    }
    if (!data) {
      box.replaceChildren(el("h2", {}, "Providers"), el("p", { class: "hint" }, "Loading…"));
      return;
    }
    if (!data.installed) {
      box.replaceChildren(
        el("h2", {}, "Providers"),
        el("p", { class: "hint set-lead" }, "Install OpenCode to connect xAI, OpenAI, Anthropic and the other providers from here."),
        installBox);
      if (!installStarted) { installStarted = true; mountInstall(installBox, { onFound: load }); }
      return;
    }
    const custom = { id: "custom", name: "Custom / OpenAI-compatible", needsUrl: true, custom: true, hint: "Provider id, base URL, one model id, and an optional API key." };
    box.replaceChildren(...[
      el("h2", {}, "Providers"),
      el("p", { class: "hint set-lead" }, "Connect LLM providers for OpenCode. Keys stay in OpenCode; HobStack never shows them again."),
      data.error ? el("p", { class: "upd-error" }, data.error) : null,
      el("div", { class: "prov-list" }, (data.providers || []).map(row), row(custom)),
    ].filter(Boolean));
  }

  draw();
  load();
  return box;
}
