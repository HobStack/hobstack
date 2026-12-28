// setup-logic.js: the pure part of the first start's setup (setup-first.js). No DOM, tested with node --test.
import { ZONES } from "./theme-logic.js";

export const CREATOR = "HobStack - Creator"; // the project HobStack starts with (web/seed_creator.go)

// STEPS: page = what is shown behind: "home" (where the chosen way opens), "board", "projects", "chat" (the board with the
// agent's panel open; not right after a board step: the panel opens with the page)
export const STEPS = [
  { key: "work", page: "home" },
  { key: "theme", page: "board" },
  { key: "nav", page: "board", zones: ["nav", "menu", "brand"] },
  { key: "board", page: "board", zones: ["board", "card", "density"] },
  { key: "projects", page: "projects", zones: ["projects"] },
  { key: "chat", page: "chat", zones: ["chat"] },
  { key: "done", page: "home" },
];

// stepAt: the saved step; anything broken = the first
export function stepAt(raw) {
  const n = Number(raw);
  return Number.isInteger(n) && n > 0 && n < STEPS.length ? n : 0;
}

// sampleProject: the project shown behind: the creator one, else the first with a team
export function sampleProject(projects) {
  const list = projects || [];
  return list.find((p) => p.name === CREATOR) || list.find((p) => p.team?.length) || list[0] || null;
}

export function pageOf(step, { assistant, project }) {
  const board = project ? `#/p/${project.id}/tasks` : "#/";
  if (step.page === "projects") return "#/";
  if (step.page === "home") return assistant ? "#/kai" : board;
  return board;
}

const known = (zone, v) => (ZONES[zone].includes(v) ? v : null);

// zoneValue: what the zone shows now: the user's choice, else the theme's, else the default
export function zoneValue(state, zone) {
  return known(zone, state?.overrides?.[zone]) || themeValue(state, zone);
}
function themeValue(state, zone) { return known(zone, state?.active?.manifest?.layout?.[zone]) || ZONES[zone][0]; }

// withZone: the overrides after a pick; what the theme already gives is no override, so a later theme can still change it
export function withZone(state, zone, value) {
  const o = { ...(state?.overrides || {}) };
  if (value === themeValue(state, zone)) delete o[zone]; else o[zone] = value;
  return o;
}

// zonesOf: the step's zones that do something now: the menu's place and the logo's name show only beside a sidebar / not in a rail
export function zonesOf(step, state) {
  const nav = zoneValue(state, "nav");
  return (step.zones || []).filter((z) => (z === "menu" ? nav !== "top" : z === "brand" ? nav !== "rail" : true));
}
