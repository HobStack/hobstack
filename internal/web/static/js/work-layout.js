// work-layout.js: how the user works, chosen on the first start (GET /api/appearance workLayout): "assistant" = tabs with Kai
// and the projects' leads, projects open on their lead's chat; "board" = the projects and their boards. theme.js brings the
// value (the cached one first), setAppearance({ workLayout }) changes it. <html data-work="assistant"> is a stable theme hook.
import { EMBEDDED } from "./embed.js";

let value = null; // null = not known yet, "" = not chosen
const listeners = new Set();

export const layoutKnown = () => value !== null;
export const layoutChosen = () => !!value;
// inside another machine's frame the tabs are the outer window's, so the page there is always the board one
export const assistantLayout = () => !EMBEDDED && value === "assistant";

// onWorkLayout: fn() after each change (here or in another window). Returns the unsubscribe function.
export function onWorkLayout(fn) { listeners.add(fn); return () => listeners.delete(fn); }

export function takeWorkLayout(v) {
  const next = typeof v === "string" ? v : null;
  if (next === value) return;
  value = next;
  if (assistantLayout()) document.documentElement.setAttribute("data-work", "assistant");
  else document.documentElement.removeAttribute("data-work");
  for (const fn of listeners) fn();
}
