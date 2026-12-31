// setup-first.js: the setup of the first start: how you work, the theme, then every layout, each choice applied at once to the
// real page behind the panel. Nothing dims the page and nothing in it can be clicked meanwhile. Skip keeps what is shown.
// Settings > Interface "Set up again" starts it over.
import { api } from "./api.js";
import { el, toast } from "./ui.js";
import { setAppearance } from "./theme.js";
import { workCards } from "./work-choice.js";
import { ZONE_TEXT, SCHEMATICS, swatches } from "./layout-tiles.js";
import { ZONES } from "./theme-logic.js";
import { STEPS, CREATOR, stepAt, sampleProject, pageOf, zoneValue, withZone, zonesOf } from "./setup-logic.js";
import { loadProjects } from "./project-cache.js";
import { leadFor } from "./lead-logic.js";
import { personaName } from "./persona.js";
import { introDone, finishIntro, resetOnboarding, showTip } from "./onboarding.js";
import { EMBEDDED } from "./embed.js";

const STEP_KEY = "hobstack-setup-step"; // where it was left (a reload goes on from there)
const DRAWER_KEY = "hobstack-drawer";   // workspace.js: the agent's panel open or closed

const TITLES = {
  work: ["How do you want to work?", "Welcome to HobStack. Pick a way; everything behind this panel changes as you choose."],
  theme: ["Pick a look", "You can add more themes later, or have one made for you."],
  nav: ["Navigation", ""],
  board: ["The board", "Every piece of work is a card that moves from Queued to Done."],
  chat: ["An agent's chat", "Where the chat opens on a project's board."],
  projects: ["Your projects", "How the list of projects is shown."],
  done: ["You're set", "Change any of this later in Settings → Appearance."],
};

const get = (key) => { try { return localStorage.getItem(key); } catch { return null; } };
const put = (key, v) => { try { v === null ? localStorage.removeItem(key) : localStorage.setItem(key, v); } catch { /* no storage */ } };

let open = false;

// maybeShowSetup: on the first start, once Claude Code is there (claude-setup.js) and no update window is up
export async function maybeShowSetup() {
  if (open || EMBEDDED || introDone() || document.querySelector(".cs-overlay, .upd-overlay")) return;
  const left = get(STEP_KEY);
  if (left === null && !/^#?\/?$/.test(location.hash || "#/")) return; // it starts on the first page; a reload goes on anywhere
  open = true;
  try {
    const state = await api("/api/appearance");
    if (left === null && state.workLayout) { finishIntro(); open = false; showTip(); return; } // chosen in another browser
    const [themes, projects] = await Promise.all([api("/api/themes"), loadProjects()]);
    if (document.querySelector(".cs-overlay, .upd-overlay")) { open = false; return; }
    run(state, themes, projects, stepAt(left));
  } catch { open = false; } // the next page tries again
}

// setupAgain: Settings > Interface
export function setupAgain() {
  resetOnboarding();
  put(STEP_KEY, "0");
  maybeShowSetup();
}

function run(state, themes, projects, at) {
  const project = sampleProject(projects), drawer = get(DRAWER_KEY);
  let busy = false;
  const box = el("section", { class: "first-setup", role: "dialog", "aria-modal": "true", "aria-label": "Set up HobStack", tabindex: "-1" });
  const view = document.getElementById("view");

  // the page keeps its keys to itself: only the panel hears them
  const onKey = (e) => { if (!box.contains(e.target)) { e.stopPropagation(); if (e.key === "Tab") { e.preventDefault(); box.focus(); } } };

  function show() {
    const step = STEPS[at];
    if (step.page === "chat") put(DRAWER_KEY, "1"); else put(DRAWER_KEY, drawer);
    const to = pageOf(step, { assistant: state.workLayout === "assistant", project });
    if (location.hash !== to) location.hash = to;
  }
  function go(n) { at = n; put(STEP_KEY, String(at)); draw(); show(); box.focus(); }

  async function save(patch) {
    if (busy) return;
    busy = true;
    try { state = await setAppearance(patch); } catch (err) { toast(err.message); }
    busy = false;
    if (box.isConnected) { draw(); show(); }
  }

  async function close(to) {
    if (!state.workLayout) await save({ workLayout: "board" }); // skipped: the board, as HobStack always was
    finishIntro();
    put(STEP_KEY, null);
    put(DRAWER_KEY, drawer);
    document.removeEventListener("keydown", onKey, true);
    view.inert = false;
    document.body.classList.remove("setting-up");
    box.remove();
    open = false;
    if (to && location.hash !== to) location.hash = to; else showTip();
  }

  function choices() {
    const step = STEPS[at];
    if (step.key === "work") return workCards(state.workLayout, (way) => save({ workLayout: way }));
    if (step.key === "theme") {
      const active = state.theme || "default";
      return el("div", { class: "fs-themes", role: "group", "aria-label": "Theme" }, themes.map((t) => el("button", { type: "button", class: "fs-theme", "data-slug": t.slug,
        "aria-pressed": String(t.slug === active), onclick: () => save({ theme: t.slug === "default" ? "" : t.slug }) },
        t.previewUrl ? el("img", { class: "ap-preview", src: `${t.previewUrl}?v=${encodeURIComponent(t.rev || "")}`, alt: "" }) : swatches(t),
        el("span", {}, t.manifest?.name || t.slug))));
    }
    if (step.key === "done") return null;
    const zones = zonesOf(step, state);
    return zones.map((zone) => el("div", { class: "fs-zone" },
      zones.length > 1 ? el("span", { class: "fs-label" }, ZONE_TEXT[zone][0]) : null,
      el("div", { class: "fs-tiles", role: "group", "aria-label": ZONE_TEXT[zone][0] }, ZONES[zone].map((v) => el("button", { type: "button", class: "fs-tile", "data-zone": zone, "data-value": v,
        "aria-pressed": String(v === zoneValue(state, zone)), onclick: () => save({ overrides: withZone(state, zone, v) }) },
        SCHEMATICS[zone][v](), el("span", {}, ZONE_TEXT[zone][2][v]))))));
  }

  function ends() {
    const talk = state.workLayout === "assistant";
    const creator = projects.find((p) => p.name === CREATOR), lead = creator && leadFor(creator);
    return [
      lead ? el("button", { type: "button", class: "btn small", onclick: () => close(`#/p/${creator.id}/chat/${lead.id}`) }, "Make a theme or a mod") : null,
      el("button", { type: "button", class: "btn small", onclick: () => close("#/setup") }, "Set up a project with AI"),
      el("button", { type: "button", class: "btn small primary", onclick: () => close(talk ? "#/kai" : "#/") }, talk ? `Talk to ${personaName()}` : "Go to my projects"),
    ];
  }

  function draw() {
    const step = STEPS[at], [title, text] = TITLES[step.key], last = at === STEPS.length - 1;
    const on = document.activeElement, keep = box.contains(on) ? [on.dataset.zone, on.dataset.value, on.dataset.way, on.dataset.slug] : null;
    box.replaceChildren(
      el("div", { class: "fs-head" }, el("h2", {}, title), last ? "" : el("button", { type: "button", class: "btn small ghost", onclick: () => close(location.hash) }, "Skip setup")),
      text ? el("p", {}, text) : "",
      ...[choices()].flat().filter(Boolean),
      el("div", { class: "intro-foot" },
        el("div", { class: "intro-dots", role: "img", "aria-label": `Step ${at + 1} of ${STEPS.length}` }, STEPS.map((_, i) => el("span", { class: i === at ? "on" : "" }))),
        el("div", { class: "upd-actions" },
          at > 0 ? el("button", { type: "button", class: "btn small", onclick: () => go(at - 1) }, "Back") : null,
          last ? ends() : el("button", { type: "button", class: "btn small primary", disabled: step.key === "work" && !state.workLayout, onclick: () => go(at + 1) }, "Next"))));
    // the pressed tile was drawn again: the keyboard stays on it
    if (keep?.some(Boolean)) [...box.querySelectorAll("button")].find((b) => [b.dataset.zone, b.dataset.value, b.dataset.way, b.dataset.slug].every((v, i) => v === keep[i]))?.focus();
  }

  document.addEventListener("keydown", onKey, true);
  view.inert = true;
  document.body.classList.add("setting-up");
  document.body.append(box);
  go(at);
}
