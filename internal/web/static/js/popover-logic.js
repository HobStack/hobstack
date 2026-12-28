// popover-logic.js: where the panel of a button on the top bar opens (the bell, Other machines); position: fixed coordinates.
// Pure; tested in scripts/jstest/popover.test.mjs.

// panelPlace: button = its rect, panel = {width, height}, win = {width, height}. beside: the bar is a column on the left (side /
// rail): the panel opens at its right, moved up until it fits. Else under the button, right edges aligned.
export function panelPlace(button, panel, win, beside) {
  const fit = (v, size, room) => Math.round(Math.max(8, Math.min(v, room - size - 8)));
  return beside ? { left: Math.round(button.right + 12), top: fit(button.top, panel.height, win.height) }
    : { left: fit(button.right - panel.width, panel.width, win.width), top: Math.round(button.bottom + 6) };
}

// inSidebar: the bar is a column on the left now (under 1100 px it goes back to the top, layouts.css)
export function inSidebar() {
  const nav = document.documentElement.dataset.nav;
  return !!nav && nav !== "top" && window.innerWidth > 1100;
}
