// wait-bar.js: the line above a chat's field (Kai's page, a lead's page) that says what waits on the user: one thing by its
// name, several as a number that opens the list. × puts it away until something new waits. The rows come from the work column
// (kai-work.js, kai-logic.js waitingRows). Stable class: .wait-bar.
import { el } from "./ui.js";
import { waitBarView } from "./kai-logic.js";

const KEY = "hobstack-wait-away"; // the rows put away with ×
const away = () => { try { return JSON.parse(localStorage.getItem(KEY) || "[]") || []; } catch { return []; } };

// waitBar: manyProjects = the rows name their project. Returns { el, set(rows) }.
export function waitBar({ manyProjects = false } = {}) {
  const box = el("div", { class: "wait-bar", role: "status", hidden: true });
  let rows = [], open = false, drawn = "";
  const link = (r) => el("a", { href: r.href, "data-focus": "wait-" + r.key }, el("span", { class: "wait-text" }, r.line), manyProjects ? el("span", { class: "wait-project" }, r.project.name) : null);
  function draw() {
    const v = waitBarView(rows, away()), now = JSON.stringify([v.rows.map((r) => [r.key, r.line, r.href]), open]);
    if (now === drawn) return;
    drawn = now;
    box.hidden = !v.rows.length;
    if (box.hidden) { open = false; box.replaceChildren(); return; }
    const one = v.rows.length === 1;
    box.replaceChildren(
      el("div", { class: "wait-head" }, el("span", { class: "wait-dot", "aria-hidden": "true" }, "!"),
        one ? link(v.rows[0]) : el("button", { type: "button", class: "wait-more", "aria-expanded": String(open), onclick: () => { open = !open; draw(); box.querySelector(".wait-more")?.focus(); } }, v.title, el("span", { class: "wait-caret", "aria-hidden": "true" }, "›")),
        el("button", { type: "button", class: "wait-x", title: "Hide until something new waits", "aria-label": "Hide until something new waits", onclick: () => {
          try { localStorage.setItem(KEY, JSON.stringify([...new Set([...away(), ...v.rows.map((r) => r.key)])].slice(-300))); } catch { /* it comes back */ }
          open = false;
          draw();
        } }, "×")),
      !one && open ? el("div", { class: "wait-list" }, v.rows.map(link)) : "");
  }
  return { el: box, set(next) { rows = next; draw(); } };
}
