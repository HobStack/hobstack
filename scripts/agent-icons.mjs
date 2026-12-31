// agent-icons.mjs: builds the agents' avatar shapes from assets/agents-icons/NN-name.svg into one sprite,
// internal/web/static/agent-shapes.svg. Per icon: <symbol id="bot-name"> the body in currentColor, "eyes-name" the eyes (cut out
// of the body by a mask in the source) in --bot-eyes, and eight faces drawn where the eyes are: "happy-name" (^ ^),
// "shut-name" (- -), "wow-name" (surprised), "hey-name" (happy eyes, open smile: it has news), "mad-name", "dizzy-name",
// "ask-name" (its eyes, one brow up) and "hurt-name" (sad, with a plaster). Run after adding an icon: node scripts/agent-icons.mjs, and add its name to SHAPES in
// internal/web/static/js/bot-logic.js (a test compares them).
import { wowPath, heyPath, madPath, dizzyPath, askPath, hurtPath, plasterAt, PLASTER } from "../internal/web/static/js/bot-logic.js";
import { readdirSync, readFileSync, writeFileSync } from "node:fs";

const dir = new URL("../assets/agents-icons/", import.meta.url);
// group: the <g transform><path>...</g> inside an element, without spaces between the tags
const group = (text, file) => {
  const m = /<g transform="([^"]+)">\s*((?:<path d="[^"]+"\/>\s*)+)<\/g>/.exec(text);
  if (!m) throw new Error(`${file}: not the expected shape`);
  return (style) => `<g transform="${m[1]}" ${style}>${m[2].replace(/>\s+/g, ">")}</g>`;
};
// centers: the middle of each eye, in the icon's 100 x 100 (the paths have only absolute M, then relative c / l / h / v / z)
const centers = (text, file) => {
  const [, tx, ty, kx, ky] = /translate\(([-\d.]+) ([-\d.]+)\) scale\(([-\d.]+) ([-\d.]+)\)/.exec(text).map(Number);
  return [...text.matchAll(/<path d="([^"]+)"/g)].map(([, d]) => {
    let x = 0, y = 0, cmd = "", nums = [];
    const xs = [], ys = [], size = { M: 2, l: 2, h: 1, v: 1, c: 6 };
    for (const [tok] of d.matchAll(/[a-zA-Z]|-?[\d.]+/g)) {
      if (/[a-zA-Z]/.test(tok)) { cmd = tok; nums = []; if (cmd !== "z" && !size[cmd]) throw new Error(`${file}: path command ${cmd}`); continue; }
      nums.push(Number(tok));
      if (nums.length < size[cmd]) continue;
      if (cmd === "M") [x, y] = nums;
      else if (cmd === "h") x += nums[0];
      else if (cmd === "v") y += nums[0];
      else { x += nums.at(-2); y += nums.at(-1); }
      nums = [];
      xs.push(x); ys.push(y);
    }
    const mid = (a) => (Math.min(...a) + Math.max(...a)) / 2;
    return [tx + mid(xs) * kx, ty + mid(ys) * ky];
  }).sort((a, b) => a[0] - b[0]);
};
const face = (eyes, half, draw) => `<path fill="none" style="stroke:var(--bot-eyes)" stroke-width="5" stroke-linecap="round" stroke-linejoin="round" d="${eyes.map(([x, y]) => draw(x.toFixed(1), y.toFixed(1), half)).join("")}"/>`;
const lines = (width, d) => `<path fill="none" style="stroke:var(--bot-eyes)" stroke-width="${width}" stroke-linecap="round" stroke-linejoin="round" d="${d}"/>`;
const symbol = (id, inner) => `<symbol id="${id}" viewBox="0 0 100 100">${inner}</symbol>`;

const symbols = readdirSync(dir).filter((f) => /^\d+-[a-z-]+\.svg$/.test(f)).sort().map((file) => {
  const text = readFileSync(new URL(file, dir), "utf8");
  const eyesText = text.slice(text.indexOf('class="bot-eyes"'), text.indexOf("</mask>"));
  const at = centers(eyesText, file), name = file.replace(/^\d+-|\.svg$/g, "");
  if (at.length !== 2) throw new Error(`${file}: ${at.length} eyes`);
  const half = Math.min(5.5, (at[1][0] - at[0][0]) / 2 - 3.5).toFixed(1); // room between the two
  return [symbol(`bot-${name}`, group(text.slice(text.indexOf('class="bot-body"')), file)('fill="currentColor"')),
    symbol(`eyes-${name}`, group(eyesText, file)('style="fill:var(--bot-eyes)"')),
    symbol(`happy-${name}`, face(at, half, (x, y, h) => `M${x - h} ${+y + 3}q${h} -9 ${2 * h} 0`)),
    symbol(`shut-${name}`, face(at, half, (x, y, h) => `M${x - h} ${y}h${2 * h}`)),
    symbol(`wow-${name}`, `<path style="fill:var(--bot-eyes)" d="${wowPath(at)}"/>`),
    symbol(`hey-${name}`, face(at, half, (x, y, h) => `M${x - h} ${+y + 3}q${h} -9 ${2 * h} 0`) + `<path style="fill:var(--bot-eyes);stroke:var(--bot-eyes)" stroke-width="2.5" stroke-linejoin="round" d="${heyPath(at)}"/>`),
    symbol(`mad-${name}`, lines(4.6, madPath(at, +half))),
    symbol(`dizzy-${name}`, lines(2.6, dizzyPath(at))),
    symbol(`ask-${name}`, `<use href="#eyes-${name}"/>` + lines(3.6, askPath(at, +half))),
    symbol(`hurt-${name}`, lines(4.6, hurtPath(at, +half)) + `<g transform="${plasterAt(at)}">${PLASTER.map(([d, c]) => `<path style="fill:${c};stroke:#14171c;stroke-width:2.5;paint-order:stroke" d="${d}"/>`).join("")}</g>`)].join("\n");
});
writeFileSync(new URL("../internal/web/static/agent-shapes.svg", import.meta.url),
  `<svg xmlns="http://www.w3.org/2000/svg">\n${symbols.join("\n")}\n</svg>\n`);
console.log(`${symbols.length} shapes`);
