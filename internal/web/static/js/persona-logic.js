// persona-logic.js: the pure part of the assistant's name and picture (persona.js). No DOM; tested in
// scripts/jstest/persona.test.mjs.

export const DEFAULT_NAME = "Kai";

// parsePersona: the assistant's prefs (app.json assistant) -> {name, avatar: the picture's address, "" = the star}. A value
// that is not one of our own files gives no picture, so nothing strange can reach an <img>.
export function parsePersona(prefs) {
  const name = typeof prefs?.name === "string" ? prefs.name.trim() : "";
  const m = typeof prefs?.avatar === "string" ? /^image:([0-9a-f]{16}\.png)$/.exec(prefs.avatar) : null;
  return { name: name || DEFAULT_NAME, avatar: m ? `/api/assistant/avatar/${m[1]}` : "" };
}

export const samePersona = (a, b) => a.name === b.name && a.avatar === b.avatar;
