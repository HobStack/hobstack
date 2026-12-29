import { api } from "./api.js";
import { el, toast } from "./ui.js";
import { personaName } from "./persona.js";
import { cachedProjects } from "./project-cache.js";

// facts-settings.js: Settings → Assistant → "What it knows about you": what the user told the assistant or it found out
// (GET /api/assistant/facts). Each line can be corrected or deleted; new ones added. Built once, so a text not saved yet stays.
export function factsSettings() {
  const list = el("ul", { class: "facts" });
  const text = el("input", { type: "text", maxlength: "300", placeholder: "Something it should know, e.g. “Never push without asking me”", "aria-label": "Something it should know" });
  const where = el("select", { class: "select-small", "aria-label": "Where it holds" }, el("option", { value: "0" }, "Everywhere"),
    [...(cachedProjects() || [])].sort((a, b) => a.name.localeCompare(b.name)).map((p) => el("option", { value: String(p.id) }, p.name)));
  const form = el("form", { class: "facts-add", onsubmit: async (e) => {
    e.preventDefault();
    if (!text.value.trim()) return;
    try {
      await api("/api/assistant/facts", { method: "POST", body: { text: text.value, projectId: Number(where.value) } });
      text.value = "";
      load();
    } catch (err) { toast(err.message); }
  } }, text, where, el("button", { type: "submit", class: "btn small" }, "Add"));
  const box = el("div", {},
    el("h3", { class: "set-sub" }, `What ${personaName()} knows about you`),
    el("p", { class: "hint set-note" }, "From your answers and from what you told it. It uses these in every conversation, so correct what is wrong."),
    el("div", { class: "set-group facts-group" }, list, form));

  let editing = 0;
  async function load() {
    if (editing) return; // not under the user's hands
    let facts;
    try { facts = await api("/api/assistant/facts"); } catch { return; }
    list.replaceChildren(...(facts.length ? facts.map(row) : [el("li", { class: "facts-none hint" }, "Nothing yet.")]));
  }
  function row(f) {
    const li = el("li", { class: "fact" });
    const show = () => li.replaceChildren(
      el("div", { class: "fact-text" },
        f.question ? el("span", { class: "hint" }, f.question) : null,
        el("span", {}, f.text), el("span", { class: "hint" }, f.project || "Everywhere")),
      el("button", { type: "button", class: "btn small ghost", onclick: edit }, "Edit"),
      el("button", { type: "button", class: "btn small ghost", onclick: async () => {
        try { await api(`/api/assistant/facts/${f.id}`, { method: "DELETE" }); } catch (err) { toast(err.message); }
        load();
      } }, "Delete"));
    const edit = () => {
      editing = f.id;
      const input = el("input", { type: "text", maxlength: "300", value: f.text, "aria-label": "What it knows",
        onkeydown: (e) => { if (e.key === "Escape") { e.stopPropagation(); done(); } if (e.key === "Enter") { e.preventDefault(); save(); } } });
      const done = () => { editing = 0; show(); };
      const save = async () => {
        try { f = { ...f, ...(await api(`/api/assistant/facts/${f.id}`, { method: "PUT", body: { text: input.value } })), project: f.project, question: f.question }; done(); }
        catch (err) { toast(err.message); }
      };
      li.replaceChildren(input, el("button", { type: "button", class: "btn small", onclick: save }, "Save"),
        el("button", { type: "button", class: "btn small ghost", onclick: done }, "Cancel"));
      input.focus();
    };
    show();
    return li;
  }
  const changed = () => { if (box.isConnected) load(); else window.removeEventListener("hobstack-facts", changed); };
  window.addEventListener("hobstack-facts", changed);
  load();
  return box;
}
