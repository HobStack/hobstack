// bot.js: draws an avatar of bot-logic.js. The shapes are one sprite put in the page once, so a redraw never loads anything;
// a mark drawn before the sprite arrives fills in by itself.
import { el, svg } from "./ui.js";

let sprite = null;
export function needSprite() {
  sprite ||= fetch("/agent-shapes.svg").then((r) => { if (!r.ok) throw new Error(r.status); return r.text(); }).then((text) => {
    const node = document.importNode(new DOMParser().parseFromString(text, "image/svg+xml").documentElement, true);
    node.setAttribute("style", "position:absolute;width:0;height:0;overflow:hidden");
    node.setAttribute("aria-hidden", "true");
    document.body.append(node);
  }).catch(() => { sprite = null; }); // the next mark asks again
}

export const botColors = (bot) => `--bot-body:${bot.body};--bot-eyes:${bot.eyes}`;

// botMark: the shape on a tile tinted with its color; cls is the place's own class, which sizes it (style: more of it)
export function botMark(bot, cls, style = "") {
  needSprite();
  return el("span", { class: `${cls} bot-mark`, style: `${botColors(bot)};${style}`, "aria-hidden": "true" },
    svg("svg", { viewBox: "0 0 100 100" }, svg("use", { href: `#bot-${bot.shape}` }), svg("use", { href: `#eyes-${bot.shape}` })));
}

// botShape: only the shape, inside another drawing (the team canvas)
export function botShape(bot, x, y, size) {
  needSprite();
  const part = (kind) => svg("use", { href: `#${kind}-${bot.shape}`, x, y, width: size, height: size });
  return svg("g", { class: "bot-shape", style: botColors(bot) }, part("bot"), part("eyes"));
}
