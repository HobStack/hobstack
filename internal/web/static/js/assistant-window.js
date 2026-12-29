// assistant-window.js: the assistant's settings in a window over its page (#/kai/settings; they were a section of Settings
// before, whose address leads here), one tab at a time (#/kai/settings/<tab>). Esc, x and a click outside close it, asking first when the name or the personality is not saved.
import { el } from "./ui.js";
import { confirmDialog } from "./dialog.js";
import { assistantSettings } from "./app-settings.js";
import { SETTINGS_TABS } from "./kai-logic.js";
import { personaName, personaMark, onPersona } from "./persona.js";

// assistantWindow: onClose() = the user closed it (the page changes the address). onTab(tab) = another tab was
// chosen. Returns { show(tab), destroy() } ("" = closed).
export function assistantWindow({ onClose, onTab }) {
  let open = null;

  function build() {
    const face = el("span", { class: "kai-face" }), title = el("h2", {});
    const settings = assistantSettings();
    const body = el("div", { class: "agent-modal-body" }, settings.el);
    const tabs = el("div", { class: "modal-tabs as-tabs", role: "tablist", "aria-label": "Assistant settings", onkeydown: (e) => {
      const step = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
      if (!step) return;
      e.preventDefault();
      const all = [...tabs.children], next = all[(all.indexOf(document.activeElement) + step + all.length) % all.length];
      next.focus();
      next.click();
    } }, SETTINGS_TABS.map(([key, label]) => el("button", { type: "button", class: "tab", role: "tab", id: `as-tab-${key}`, "data-tab": key,
      "aria-controls": `as-${key}`, onclick: () => { select(key); onTab(key); } }, label)));
    const select = (tab) => {
      for (const b of tabs.children) {
        const on = b.dataset.tab === tab;
        b.setAttribute("aria-selected", String(on));
        b.tabIndex = on ? 0 : -1;
      }
      settings.show(tab);
      body.scrollTop = 0;
    };
    const closeBtn = el("button", { type: "button", class: "modal-close", "aria-label": "Close", title: "Close", onclick: ask }, "\u00d7");
    const dialog = el("div", { class: "modal agent-modal assistant-modal", role: "dialog", "aria-modal": "true", tabindex: "-1" },
      el("div", { class: "agent-modal-head" }, face, el("div", { class: "grow" }, title, el("p", { class: "hint" }, "Assistant settings")), closeBtn),
      tabs, body);
    const draw = () => {
      face.replaceChildren(personaMark("kai-avatar", "settings"));
      title.textContent = personaName();
      dialog.setAttribute("aria-label", `Settings of ${personaName()}`);
    };
    draw();
    const stopPersona = onPersona(draw);
    const overlay = el("div", { class: "modal-overlay" }, dialog);
    let downOutside = false;
    overlay.addEventListener("mousedown", (e) => { downOutside = e.target === overlay; });
    overlay.addEventListener("click", (e) => { if (downOutside && e.target === overlay) ask(); });
    // another window over this one (the avatars, a question) takes its own Esc
    const onKey = (e) => {
      if (e.key !== "Escape" || e.defaultPrevented || document.querySelector(".hs-dialog-overlay") || [...document.querySelectorAll(".modal-overlay")].at(-1) !== overlay) return;
      e.preventDefault();
      ask();
    };
    async function ask() {
      if (settings.isDirty() && !(await confirmDialog("The name or the personality you changed is not saved. Discard it?",
        { title: "Discard your changes?", ok: "Discard", danger: true }))) return;
      onClose();
    }
    const back = document.activeElement;
    document.addEventListener("keydown", onKey);
    document.body.append(overlay);
    dialog.focus({ preventScroll: true });
    return { select, close: () => {
      stopPersona();
      document.removeEventListener("keydown", onKey);
      overlay.remove();
      if (back?.isConnected) back.focus({ preventScroll: true });
    } };
  }

  const close = () => { open?.close(); open = null; };
  return { show(tab) { if (!tab) close(); else (open ||= build()).select(tab); }, destroy: close };
}
