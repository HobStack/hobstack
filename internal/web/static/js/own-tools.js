import { api } from "./api.js";
import { el, toast } from "./ui.js";
import { toggle } from "./app-settings.js";
import { confirmDialog } from "./dialog.js";
import { personaName } from "./persona.js";
import { ownState, ownSections, changingTools } from "./own-logic.js";

// own-tools.js: Assistant settings → "Skills & MCP": what the assistant has, borrowed from Library or only its own.
const path = (it) => `/api/assistant/library/${it.id}`;

export function ownTools() {
  const box = el("div", {}, el("p", { class: "hint" }, "Loading…"));
  const opened = new Set(); // the servers whose tools are unfolded
  let items = [];

  async function load() {
    if (box.contains(document.activeElement) && document.activeElement.value && document.activeElement.type === "password") return; // a key being typed
    try { items = await api("/api/assistant/library"); } catch (err) { box.replaceChildren(el("p", { class: "hint" }, err.message)); return; }
    draw();
  }
  async function put(it, body) {
    try {
      const now = await api(path(it), { method: "PUT", body });
      items = items.map((x) => (x.id === now.id ? now : x));
    } catch (err) { toast(err.message); }
    draw();
  }

  function draw() {
    const s = ownSections(items);
    const label = document.activeElement && box.contains(document.activeElement) ? document.activeElement.getAttribute("aria-label") : "";
    box.replaceChildren(
      ...section("MCP servers", "#/library/mcp/add?for=assistant", s.mcp, "No servers yet."),
      ...section("Skills", "#/library/skill/add?for=assistant", s.skill, "No skills yet."));
    if (label) [...box.querySelectorAll("[aria-label]")].find((n) => n.getAttribute("aria-label") === label)?.focus({ preventScroll: true });
  }

  const section = (title, add, list, none) => [
    el("div", { class: "own-head" }, el("h3", { class: "set-sub" }, title), el("a", { class: "btn small", href: add, "aria-label": `Add to ${title}` }, "+ Add")),
    el("div", { class: "set-group" }, list.length ? list.map(row) : el("p", { class: "hint facts-none" }, none))];

  function row(it) {
    const state = ownState(it);
    return el("div", { class: "own-item" },
      el("div", { class: "own-top" },
        el("div", { class: "own-text" },
          el("span", { class: "own-name" }, el("strong", {}, it.name), it.own ? el("span", { class: "own-tag" }, `Only ${personaName()}'s`) : null),
          el("span", { class: "hint", title: it.description }, it.description)),
        it.own ? el("button", { type: "button", class: "btn small ghost", "aria-label": `Remove ${it.name}`, onclick: () => remove(it) }, "Remove") : null,
        toggle(it.on, it.name, (on) => put(it, { on }))),
      state ? el("div", { class: "own-line" }, el("span", { class: `own-state ${state.tone}` }, state.text), actions(it)) : null,
      it.on ? it.secrets.map((k) => key(it, k)) : null,
      it.on && it.kind === "mcp" ? tools(it) : null);
  }

  function actions(it) {
    const out = [];
    if (it.signIn && !it.signIn.connected) out.push(el("button", { type: "button", class: "btn small primary", "aria-label": `Connect ${it.name}`, onclick: () => signIn(it) }, "Connect"));
    if (it.signIn?.connected && it.signIn.own) out.push(el("button", { type: "button", class: "btn small ghost", "aria-label": `Disconnect ${it.name}`, onclick: async () => {
      try { await api(`${path(it)}/oauth`, { method: "DELETE" }); } catch (err) { toast(err.message); }
      load();
    } }, "Disconnect"));
    if (it.toolsError && ownState(it).tone === "bad") out.push(el("button", { type: "button", class: "btn small", "aria-label": `Try ${it.name} again`, onclick: async (e) => {
      e.currentTarget.disabled = true;
      try { await api(`${path(it)}/check`, { method: "POST" }); } catch (err) { toast(err.message); }
      load();
    } }, "Try again"));
    return out;
  }

  async function signIn(it) {
    try {
      const { url } = await api(`${path(it)}/oauth/start`, { method: "POST" });
      const w = window.open(url, "_blank");
      if (w) { try { w.opener = null; } catch { /* another origin */ } }
      if (!w && !window.hobstackApp) toast(`Your browser blocked the sign-in page for ${it.name}.`, "error", { label: "Open it", onClick: () => window.open(url, "_blank") });
      else toast(`Sign in to ${it.name} in your browser, then come back here.`, "ok");
    } catch (err) { toast(err.message); }
  }

  function key(it, k) {
    const input = el("input", { type: "password", autocomplete: "new-password", "aria-label": `${it.name}: ${k.name}`,
      placeholder: k.set ? "Saved, type to replace" : k.global ? "From the Library, type to replace" : "Not set",
      onkeydown: (e) => { if (e.key === "Enter") { e.preventDefault(); input.blur(); } },
      onchange: () => { const v = input.value; if (v) { input.value = ""; put(it, { secrets: { [k.name]: v } }); } } });
    return el("label", { class: "own-key" }, el("span", { class: "mono" }, k.name), input);
  }

  // tools: the ones that change something, each off until the user allows it
  function tools(it) {
    const list = changingTools(it);
    if (it.readOnly || !list.length) return null;
    return el("details", { class: "own-tools", open: opened.has(it.id), ontoggle: (e) => { if (e.target.open) opened.add(it.id); else opened.delete(it.id); } },
      el("summary", {}, `Let it change things (${list.filter((t) => t.allowed).length} of ${list.length})`),
      list.map((t) => el("div", { class: "own-tool" },
        el("div", { class: "own-text" }, el("span", { class: "mono" }, t.name), t.description ? el("span", { class: "hint", title: t.description }, t.description) : null),
        toggle(t.allowed, `${it.name}: ${t.name}`, (on) => put(it, { allowed: list.filter((x) => (x === t ? on : x.allowed)).map((x) => x.name) })))));
  }

  async function remove(it) {
    if (!(await confirmDialog(`Remove ${it.name}? Its keys and its sign-in go too.`, { ok: "Remove", danger: true }))) return;
    try { await api(path(it), { method: "DELETE" }); } catch (err) { toast(err.message); }
    load();
  }

  const changed = () => { if (box.isConnected) load(); else window.removeEventListener("hobstack-own-tools", changed); };
  window.addEventListener("hobstack-own-tools", changed);
  load();
  return box;
}
