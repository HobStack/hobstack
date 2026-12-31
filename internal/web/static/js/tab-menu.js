// tab-menu.js: the small menu of a right click on a tab (project-tabs.js) or on a file's link (paths.js). Looks like the cards' "⋯" menu (.card-menu).
import { el } from "./ui.js";
import { hideTip } from "./rail-tip.js";

let close = null; // the open menu's, one at a time

// tabMenu(e, node, [[label, act]...]): e = the contextmenu event on node (the menu key gives no useful position: beside node then)
export function tabMenu(e, node, items) {
  close?.();
  hideTip();
  const before = document.activeElement;
  const box = el("div", { class: "card-menu tab-menu", role: "menu" }, items.map(([label, act]) =>
    el("button", { type: "button", role: "menuitem", onclick: () => { close?.(); act(); } }, label)));
  document.body.append(box);
  const r = node.getBoundingClientRect(), keyed = e.button !== 2 && !e.ctrlKey;
  const x = keyed ? r.left + 12 : e.clientX, y = keyed ? r.bottom - 6 : e.clientY;
  box.style.left = `${Math.max(8, Math.min(x, innerWidth - box.offsetWidth - 8))}px`;
  box.style.top = `${Math.max(8, Math.min(y, innerHeight - box.offsetHeight - 8))}px`;
  const all = [...box.children];
  const outside = (ev) => { if (!box.contains(ev.target)) close?.(); };
  const keys = (ev) => {
    if (ev.key === "Tab") { close?.(); return; }
    const step = { ArrowDown: 1, ArrowUp: -1 }[ev.key];
    if (!step && ev.key !== "Escape") return;
    ev.preventDefault();
    ev.stopPropagation();
    if (step) all[(all.indexOf(document.activeElement) + step + all.length) % all.length].focus();
    else { close?.(); before?.focus?.({ preventScroll: true }); }
  };
  const gone = () => close?.();
  close = () => {
    close = null;
    box.remove();
    document.removeEventListener("pointerdown", outside, true);
    document.removeEventListener("keydown", keys, true);
    window.removeEventListener("hashchange", gone);
    window.removeEventListener("blur", gone);
  };
  document.addEventListener("pointerdown", outside, true);
  document.addEventListener("keydown", keys, true);
  window.addEventListener("hashchange", gone);
  window.addEventListener("blur", gone);
  all[0].focus({ preventScroll: true });
}
