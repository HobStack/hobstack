// persona.js: the assistant's name and picture, as the user chose them (Settings → Assistant → Persona). Everything that
// names it reads them here, and onPersona tells when they change (assistant.js calls setPersona with the server's prefs).
// The last ones are kept in localStorage, so the first menu of a page load already has the right name.
import { el } from "./ui.js";
import { botMark } from "./bot.js";
import { liveMark } from "./bot-live.js";
import { parsePersona, samePersona } from "./persona-logic.js";

const STORE_KEY = "hobstack-persona"; // {name, avatar} as in the prefs

function stored() {
  try { return JSON.parse(localStorage.getItem(STORE_KEY) || "null"); } catch { return null; }
}

let current = null; // read at the first use
const get = () => (current ||= parsePersona(stored()));
let text = ""; // the personality: nobody draws it but its form, which follows the other tabs
const listeners = new Set();

export const personaName = () => get().name;
export const personaKey = () => JSON.stringify(get()); // changes when the name or the picture does
export const personaAvatar = () => !!(get().avatar || get().bot); // it has a picture of its own

// personaMark: the picture, otherwise the star; cls sizes it; place: a drawn avatar lives there (bot-live.js)
export function personaMark(cls, place = "") {
  const { avatar: url, bot } = get();
  if (bot) return place ? liveMark(bot, cls, { place, id: "kai" }) : botMark(bot, cls);
  return url ? el("span", { class: `${cls} persona-image`, "aria-hidden": "true" }, el("img", { src: url, alt: "", draggable: "false" }))
    : el("span", { class: cls, "aria-hidden": "true" }, "✦");
}

export function setPersona(prefs) {
  const next = parsePersona(prefs);
  const nextText = prefs?.persona || "";
  if (samePersona(next, get()) && text === nextText) return;
  current = next;
  text = nextText;
  try { localStorage.setItem(STORE_KEY, JSON.stringify({ name: prefs?.name || "", avatar: prefs?.avatar || "" })); } catch { /* not kept */ }
  for (const fn of listeners) fn(prefs || {});
}

// onPersona: fn(prefs) at every change of the name, the picture or the personality -> stop()
export function onPersona(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}
