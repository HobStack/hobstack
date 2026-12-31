// picker-logic.js: the pure part of the searchable list (agent-picker.js); tested in scripts/jstest/picker.test.mjs.
import { fold } from "./omnibox-logic.js";

// matchChoices: the choices whose name or role holds the text, without case or diacritics
export function matchChoices(choices, text) {
  const q = fold(text.trim());
  return q ? choices.filter((c) => fold(c.name).includes(q) || fold(c.role || "").includes(q)) : choices;
}
