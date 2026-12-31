// reply-choices.js: the short answers under an agent's or the assistant's last message, as buttons: a press sends that text, and
// what is typed in the field stays. app.css hides them once something newer was written under the message.
import { el } from "./ui.js";

// send(text) -> a promise of whether it was sent
export function choicesNode(list, send) {
  if (!list?.length) return null;
  const box = el("div", { class: "msg-choices", role: "group", "aria-label": "Quick answers" }, list.map((text) =>
    el("button", { type: "button", class: "btn small", title: "Send this answer", onclick: async () => {
      const buttons = [...box.querySelectorAll("button")];
      if (buttons.some((b) => b.disabled)) return;
      buttons.forEach((b) => { b.disabled = true; });
      if (!(await send(text))) buttons.forEach((b) => { b.disabled = false; });
    } }, text)));
  return box;
}
