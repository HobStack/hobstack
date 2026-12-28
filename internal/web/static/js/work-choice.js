// work-choice.js: "How do you want to work?": the two ways as cards with a small drawing, shared by the intro of the first
// start (onboarding.js), the one-time card on Projects (projects.js) and Settings → Appearance → Layout. The value itself is
// work-layout.js's.
import { el, svg, toast } from "./ui.js";
import { setAppearance } from "./theme.js";
import { personaName } from "./persona.js";
import { layoutKnown, layoutChosen } from "./work-layout.js";
import { introDone } from "./onboarding.js";

const box = (x, y, w, h, o = 0.35, rx = 1.5) => svg("rect", { x, y, width: w, height: h, rx, fill: "currentColor", "fill-opacity": o });
const frame = (...shapes) => svg("svg", { viewBox: "0 0 96 60", class: "work-sketch", "aria-hidden": "true" },
  svg("rect", { x: 0.75, y: 0.75, width: 94.5, height: 58.5, rx: 4, fill: "none", stroke: "currentColor", "stroke-opacity": 0.45, "stroke-width": 1.5 }), ...shapes);

const WAYS = {
  assistant: {
    name: "Assistant",
    text: () => `You talk to ${personaName()} and to each project's lead. The tabs are people; the work shows beside the chat.`,
    sketch: () => frame(box(5, 5, 14, 6, 0.8), box(21, 5, 18, 6), box(41, 5, 18, 6),
      box(6, 18, 34, 8, 0.3, 3), box(24, 30, 36, 8, 0.7, 3), box(6, 46, 54, 8, 0.2, 3), box(68, 16, 23, 9, 0.3), box(68, 28, 23, 9, 0.3), box(68, 40, 23, 9, 0.3)),
  },
  board: {
    name: "Board + assistant",
    text: () => `Each project opens on its board of tasks. ${personaName()} stays one click away, on every page.`,
    sketch: () => frame(box(5, 5, 18, 6, 0.8), box(25, 5, 18, 6), box(45, 5, 18, 6),
      box(6, 17, 19, 36, 0.3), box(28, 17, 19, 24, 0.3), box(50, 17, 19, 30, 0.3), box(72, 17, 18, 18, 0.3), svg("circle", { cx: 86, cy: 51, r: 5, fill: "currentColor", "fill-opacity": 0.8 })),
  },
};

// workCards: current = the way in use ("" = none yet), onPick(way)
export function workCards(current, onPick) {
  return el("div", { class: "work-cards", role: "group", "aria-label": "How do you want to work?" }, Object.entries(WAYS).map(([way, w]) =>
    el("button", { type: "button", class: "work-card" + (way === current ? " on" : ""), "data-way": way, "aria-pressed": String(way === current), onclick: () => onPick(way) },
      w.sketch(), el("strong", {}, w.name), el("span", {}, w.text()))));
}

// chooseWork: saves the way; true = saved
export async function chooseWork(way) {
  try { await setAppearance({ workLayout: way }); return true; } catch (err) { toast(err.message); return false; }
}

// workOffer: the card on Projects for someone who used HobStack before the choice existed; null when there is nothing to offer
export function workOffer() {
  if (!introDone() || !layoutKnown() || layoutChosen()) return null;
  const card = el("section", { class: "page-tip work-offer", role: "note" },
    el("div", { class: "page-tip-text" }, el("strong", {}, "New: work by talking"),
      el("p", {}, `Tabs with ${personaName()} and your projects' leads, each with its chat and its work. The boards stay one click away; change it any time in Settings → Appearance.`)),
    el("div", { class: "work-offer-actions" },
      el("button", { type: "button", class: "btn small", onclick: async () => { if (await chooseWork("board")) card.remove(); } }, "No, thanks"),
      el("button", { type: "button", class: "btn small primary", onclick: async () => { if (await chooseWork("assistant")) location.hash = "#/kai"; } }, "Try it")));
  return card;
}
