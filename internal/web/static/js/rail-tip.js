// rail-tip.js: with the narrow sidebar (nav rail) the conversations are only icons: on hover or keyboard focus a small box at the
// icon's right says whose it is. An element asks for it with data-tip (the name), data-tip-sub (the project) and data-tip-more
// (the state, the shortcut). The box is on body: the list of tabs scrolls and would cut it. Stable theme hook: .rail-tip.
import { el } from "./ui.js";
import { inSidebar } from "./popover-logic.js";

let pressed = "", at = [0, 0]; // whose icon was clicked, and where: its box stays away until the mouse goes elsewhere
let box = null, of = null, title = ""; // title: the icon's own, off while the box shows (the browser would draw it too)

export function hideTip() {
  box?.remove();
  if (of && title) of.title = title;
  title = "";
  box = of = null;
}

const whose = (n) => `${n.dataset.tip}/${n.dataset.tipSub || ""}`;

function show(node) {
  if (node === of || whose(node) === pressed) return;
  pressed = "";
  hideTip();
  if (!inSidebar() || document.documentElement.dataset.nav !== "rail" || !node.closest(".tb-row1")) return;
  title = node.title;
  if (title) { node.setAttribute("aria-label", title); node.removeAttribute("title"); }
  const { tip, tipSub, tipMore } = node.dataset;
  of = node;
  box = el("div", { class: "rail-tip", "aria-hidden": "true" }, el("strong", {}, tip),
    tipSub ? el("span", { class: "rail-tip-sub" }, tipSub) : null, tipMore ? el("span", { class: "rail-tip-more" }, tipMore) : null);
  document.body.append(box);
  const r = node.getBoundingClientRect();
  box.style.left = `${Math.round(r.right + 14)}px`;
  box.style.top = `${Math.round(Math.max(8, Math.min(r.top + r.height / 2 - box.offsetHeight / 2, window.innerHeight - box.offsetHeight - 8)))}px`;
}

const target = (e) => (e.target instanceof Element ? e.target.closest("[data-tip]") : null);

// startRailTips: once, from app.js
export function startRailTips() {
  document.addEventListener("mouseover", (e) => { const n = target(e); if (n) show(n); else { if (Math.hypot(e.clientX - at[0], e.clientY - at[1]) > 4) pressed = ""; hideTip(); } }); // not when the page changes under a still mouse
  document.documentElement.addEventListener("mouseleave", hideTip);
  document.addEventListener("focusin", (e) => { const n = target(e); if (n?.matches(":focus-visible")) show(n); else hideTip(); });
  document.addEventListener("focusout", hideTip);
  document.addEventListener("pointerdown", (e) => { const n = target(e); pressed = n ? whose(n) : ""; at = [e.clientX, e.clientY]; hideTip(); }, true);
  document.addEventListener("scroll", (e) => { if (of && e.target.contains(of)) hideTip(); }, true); // not a chat that grows
  window.addEventListener("hashchange", hideTip);
}

// refreshTip: the icons were drawn again (every few seconds): the box moves to the new icon under the mouse, or goes
export function refreshTip() {
  if (!of || of.isConnected) return;
  const next = document.querySelector(".tb-row1 [data-tip]:hover");
  if (next) show(next); else hideTip();
}
