// assistant-window.js: the assistant's settings in a window over its page (#/kai/settings; they were a section of Settings
// before, whose address leads here). Esc, x and a click outside close it, asking first when the name or the personality is not saved.
import { el } from "./ui.js";
import { confirmDialog } from "./dialog.js";
import { assistantSettings } from "./app-settings.js";
import { personaName, personaMark, onPersona } from "./persona.js";

// assistantWindow: onClose() = the user closed it (the page changes the address). Returns { show(open), destroy() }.
export function assistantWindow({ onClose }) {
  let open = null;

  function build() {
    const face = el("span", { class: "kai-face" }), title = el("h2", {});
    const settings = assistantSettings();
    const closeBtn = el("button", { type: "button", class: "modal-close", "aria-label": "Close", title: "Close", onclick: ask }, "\u00d7");
    const dialog = el("div", { class: "modal agent-modal assistant-modal", role: "dialog", "aria-modal": "true", tabindex: "-1" },
      el("div", { class: "agent-modal-head" }, face, el("div", { class: "grow" }, title, el("p", { class: "hint" }, "Assistant settings")), closeBtn),
      el("div", { class: "agent-modal-body" }, settings.el));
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
    return () => {
      stopPersona();
      document.removeEventListener("keydown", onKey);
      overlay.remove();
      if (back?.isConnected) back.focus({ preventScroll: true });
    };
  }

  const close = () => { open?.(); open = null; };
  return { show(on) { if (!on) close(); else open ||= build(); }, destroy: close };
}
