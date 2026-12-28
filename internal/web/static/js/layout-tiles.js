// layout-tiles.js: how the layout zones and the themes are drawn as choices, in Settings > Appearance (appearance-settings.js)
// and in the setup of the first start (setup-first.js).
import { el, svg } from "./ui.js";

// the zones as the user sees them: title, explanation, the label of each variant
export const ZONE_TEXT = {
  nav: ["Navigation", "Where the main menu and the project sections sit. In a window narrower than 1100 px it goes back to the top bar.",
    { top: "Top bar", side: "Sidebar", rail: "Rail" }],
  board: ["Board", "How a project's tasks are laid out.", { columns: "Columns", list: "List", grid: "Grid" }],
  chat: ["Chat", "Where an agent's chat opens. In a window narrower than 1100 px it is a drawer.",
    { drawer: "Drawer", docked: "Docked", floating: "Floating" }],
  card: ["Task cards", "How much a card on the board shows.", { normal: "Normal", compact: "Compact", large: "Large" }],
  density: ["Density", "The spacing of the board, chat, tables and these settings.", { normal: "Normal", compact: "Compact", airy: "Airy" }],
  projects: ["Projects page", "How the list of projects is shown.", { table: "Table", cards: "Cards", list: "List" }],
  brand: ["Logo", "With the sidebar or the top bar, the name next to the logo (on the top bar only in a window at least 1280 px wide). The narrow rail always shows the logo alone.", { icon: "Logo", name: "Logo and name" }],
  menu: ["Main menu", "Where Projects, Library, Mods and Settings sit when the navigation is a sidebar or a rail.", { top: "Top bar", side: "Bottom of the sidebar" }],
};

// the default palette (app.css :root), for the swatches of a theme that leaves a color out
const DEFAULT_COLORS = { "--bg": "#1b1f26", "--deep": "#14171c", "--card": "#2a3039", "--text": "#e6e9ee",
  "--amber": "#f2b544", "--teal": "#4fc3a1", "--purple": "#c79bf2" };
// the six swatches, drawn on the theme's --bg
const SWATCHES = ["--deep", "--card", "--text", "--amber", "--teal", "--purple"];
// a color we draw as a swatch: only plain color syntax (the value comes from an imported theme.json)
const COLOR = /^(#[0-9a-fA-F]{3,8}|(rgb|rgba|hsl|hsla|oklch|oklab)\([0-9a-zA-Z.,%/ +-]*\)|[a-zA-Z]+)$/;

// ---------- the schematics: one small drawing per variant (48 x 32, currentColor) ----------

function frame(...shapes) {
  return svg("svg", { viewBox: "0 0 48 32", width: "48", height: "32", class: "ap-schematic", "aria-hidden": "true" },
    svg("rect", { x: "0.75", y: "0.75", width: "46.5", height: "30.5", rx: "3", fill: "none", stroke: "currentColor", "stroke-opacity": ".45", "stroke-width": "1.5" }),
    ...shapes);
}
// box: a filled rectangle; o = its opacity
const box = (x, y, w, h, o = 0.35, rx = 1.5) => svg("rect", { x, y, width: w, height: h, rx, fill: "currentColor", "fill-opacity": o });

export const SCHEMATICS = {
  nav: {
    top: () => frame(box(2, 2, 44, 5, 0.6), box(5, 11, 38, 3), box(5, 17, 30, 3), box(5, 23, 34, 3)),
    side: () => frame(box(2, 2, 11, 28, 0.6), box(16, 6, 27, 3), box(16, 12, 22, 3), box(16, 18, 25, 3)),
    rail: () => frame(box(2, 2, 5, 28, 0.6), box(10, 6, 33, 3), box(10, 12, 28, 3), box(10, 18, 31, 3)),
  },
  board: {
    columns: () => frame(box(4, 4, 8, 24), box(14.5, 4, 8, 18), box(25, 4, 8, 22), box(35.5, 4, 8, 14)),
    list: () => frame(box(4, 4, 40, 4), box(4, 10.5, 40, 4), box(4, 17, 40, 4), box(4, 23.5, 40, 4)),
    grid: () => frame(box(4, 4, 12, 11), box(18, 4, 12, 11), box(32, 4, 12, 11), box(4, 17, 12, 11), box(18, 17, 12, 11)),
  },
  chat: {
    drawer: () => frame(box(5, 6, 20, 3, 0.25), box(5, 12, 16, 3, 0.25), box(30, 2, 16, 28, 0.6, 1)),
    docked: () => frame(box(4, 6, 22, 3), box(4, 12, 18, 3), svg("line", { x1: "30", y1: "2", x2: "30", y2: "30", stroke: "currentColor", "stroke-opacity": ".45" }),
      box(33, 5, 11, 3), box(33, 11, 9, 3)),
    floating: () => frame(box(5, 6, 34, 3, 0.25), box(5, 12, 28, 3, 0.25), box(29, 16, 15, 12, 0.6, 2.5)),
  },
  card: {
    normal: () => frame(box(8, 5, 32, 22, 0.25, 2.5), box(12, 9, 20, 3, 0.6), box(12, 15, 24, 2), box(12, 20, 14, 2)),
    compact: () => frame(box(6, 6, 36, 7, 0.25, 2), box(9, 8.5, 22, 2, 0.6), box(6, 17, 36, 7, 0.25, 2), box(9, 19.5, 18, 2, 0.6)),
    large: () => frame(box(6, 3, 36, 26, 0.25, 2.5), box(9, 6, 30, 9, 0.45), box(9, 18, 22, 3, 0.6), box(9, 23, 26, 2)),
  },
  density: {
    normal: () => frame(box(6, 6, 36, 4), box(6, 14, 36, 4), box(6, 22, 36, 4)),
    compact: () => frame(box(6, 4, 36, 3), box(6, 9.5, 36, 3), box(6, 15, 36, 3), box(6, 20.5, 36, 3), box(6, 26, 36, 3)),
    airy: () => frame(box(9, 7, 30, 5), box(9, 20, 30, 5)),
  },
  projects: {
    table: () => frame(box(4, 4, 40, 3, 0.6), box(4, 10, 40, 2), box(4, 15, 40, 2), box(4, 20, 40, 2), box(4, 25, 40, 2),
      box(20, 9, 1, 18, 0.5, 0), box(33, 9, 1, 18, 0.5, 0)),
    cards: () => frame(box(4, 4, 12, 11), box(18, 4, 12, 11), box(32, 4, 12, 11), box(4, 17, 12, 11), box(18, 17, 12, 11), box(32, 17, 12, 11)),
    list: () => frame(box(4, 4, 40, 5, 0.35, 2.5), box(4, 11, 40, 5, 0.35, 2.5), box(4, 18, 40, 5, 0.35, 2.5), box(4, 25, 40, 4, 0.35, 2)),
  },
  brand: {
    icon: () => frame(box(2, 2, 11, 28, 0.6), box(4.5, 5, 6, 6, 0.9, 3), box(16, 6, 27, 3), box(16, 12, 22, 3)),
    name: () => frame(box(2, 2, 11, 28, 0.6), box(4, 5, 3.5, 3.5, 0.9, 1.75), box(8.5, 5.5, 3.5, 2, 0.9, 1), box(16, 6, 27, 3), box(16, 12, 22, 3)),
  },
  menu: {
    top: () => frame(box(2, 2, 44, 5, 0.6), box(26, 3.5, 4, 2, 0.9, 1), box(32, 3.5, 4, 2, 0.9, 1), box(38, 3.5, 6, 2, 0.9, 1), box(5, 11, 38, 3), box(5, 17, 30, 3)),
    side: () => frame(box(2, 2, 11, 28, 0.6), box(3.5, 20, 8, 2, 0.9, 1), box(3.5, 24, 8, 2, 0.9, 1), box(16, 6, 27, 3), box(16, 12, 22, 3)),
  },
};

// swatches: a theme with no preview picture
export function swatches(t) {
  const vars = t.manifest?.vars || {};
  const color = (k) => (typeof vars[k] === "string" && COLOR.test(vars[k].trim()) ? vars[k].trim() : DEFAULT_COLORS[k]);
  // through the style property (CSSOM): a value that is not a color is simply ignored
  const paint = (node, k) => { node.style.backgroundColor = color(k); return node; };
  return paint(el("div", { class: "ap-swatches", "aria-hidden": "true" },
    SWATCHES.map((k) => paint(el("span", { class: "ap-swatch" }), k))), "--bg");
}
