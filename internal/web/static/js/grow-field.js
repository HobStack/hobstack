// grow-field.js: a message field that grows with its text: no scroll up to MAX_ROWS rows, from there on it scrolls.
export const MAX_ROWS = 6;

// growField(textarea) -> grow(): call it when the text was changed by code; typing and a new width are followed
export function growField(field) {
  const grow = () => {
    const c = getComputedStyle(field), n = (k) => parseFloat(c[k]) || 0;
    const line = n("lineHeight") || n("fontSize") * 1.4, border = n("borderTopWidth") + n("borderBottomWidth");
    field.style.height = "auto";
    if (!field.scrollHeight) return; // hidden: measured when it shows
    const need = field.scrollHeight + border, max = Math.ceil(line * MAX_ROWS + n("paddingTop") + n("paddingBottom") + border);
    field.style.height = Math.min(need, max) + "px";
    field.style.overflowY = need > max ? "auto" : "hidden";
  };
  field.addEventListener("input", grow);
  let width = 0;
  new ResizeObserver(() => {
    if (field.offsetWidth === width) return;
    width = field.offsetWidth;
    if (width) requestAnimationFrame(grow);
  }).observe(field);
  return grow;
}
