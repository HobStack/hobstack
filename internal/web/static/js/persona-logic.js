// persona-logic.js: the pure part of the assistant's name and picture (persona.js). No DOM; tested in
// scripts/jstest/persona.test.mjs.

import { parseBot, botValue } from "./bot-logic.js";

export const DEFAULT_NAME = "Raphael";
export const DEFAULT_AVATAR = "bot:flower:#ffffff:#f07a6e"; // until the user chooses another ("" in app.json)

// parsePersona: the assistant's prefs (app.json assistant) -> {name, avatar: the picture's address, "" = none; bot: the drawn avatar instead of it}. A value
// that is not one of our own files gives the default avatar, so nothing strange can reach an <img>.
export function parsePersona(prefs) {
  const name = typeof prefs?.name === "string" ? prefs.name.trim() : "";
  const m = typeof prefs?.avatar === "string" ? /^image:([0-9a-f]{16}\.png)$/.exec(prefs.avatar) : null;
  const bot = m ? null : parseBot(prefs?.avatar) || parseBot(DEFAULT_AVATAR);
  return { name: name || DEFAULT_NAME, avatar: m ? `/api/assistant/avatar/${m[1]}` : "", ...(bot ? { bot } : {}) };
}

export const samePersona = (a, b) => a.name === b.name && a.avatar === b.avatar
  && (a.bot ? botValue(a.bot) : "") === (b.bot ? botValue(b.bot) : "");

// shownPersona: the personality the form shows: the user's own, else the default one (GET /api/assistant defaultPersona)
export const shownPersona = (prefs, byDefault) => prefs?.persona || byDefault || "";

// changedFields: the form against the saved prefs -> only the fields the user edited, so a Save never puts back what
// another tab changed meanwhile
export function changedFields(saved, name, persona, byDefault = "") {
  const out = {};
  if (name.trim() !== (saved?.name || "")) out.name = name;
  if (persona.trim() !== shownPersona(saved, byDefault)) out.persona = persona;
  return out;
}

// followSaved: a field's new text when the saved value went from before to now: an untouched field follows, an edited one stays
export function followSaved(text, before, now) {
  return before !== now && text.trim() === (before || "") ? now || "" : text;
}
