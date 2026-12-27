// persona.js: the assistant's name and picture, as the user chose them (Settings → Assistant → Persona). Everything that
// names it reads them here, and onPersona tells when they change (assistant.js calls setPersona with the server's prefs).
// The last ones are kept in localStorage, so the first menu of a page load already has the right name.
import { el } from "./ui.js";
import { parsePersona, samePersona } from "./persona-logic.js";

const STORE_KEY = "hobstack-persona"; // {name, avatar} as in the prefs

function stored() {
  try { return JSON.parse(localStorage.getItem(STORE_KEY) || "null"); } catch { return null; }
}

let current = null; // read at the first use
const get = () => (current ||= parsePersona(stored()));
const listeners = new Set();

export const personaName = () => get().name;
export const personaAvatar = () => get().avatar;

// personaMark: the picture, otherwise the star; cls sizes it
export function personaMark(cls) {
  const url = get().avatar;
  return url ? el("span", { class: `${cls} persona-image`, "aria-hidden": "true" }, el("img", { src: url, alt: "", draggable: "false" }))
    : el("span", { class: cls, "aria-hidden": "true" }, "✦");
}

export function setPersona(prefs) {
  const next = parsePersona(prefs);
  if (samePersona(next, get())) return;
  current = next;
  try { localStorage.setItem(STORE_KEY, JSON.stringify({ name: prefs?.name || "", avatar: prefs?.avatar || "" })); } catch { /* not kept */ }
  for (const fn of listeners) fn();
}

// onPersona: fn at every change -> stop()
export function onPersona(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}
