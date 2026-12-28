// agent-icons.mjs: builds the agents' avatar shapes from assets/agents-icons/NN-name.svg into one sprite,
// internal/web/static/agent-shapes.svg: a <symbol id="bot-name"> per icon, the body in currentColor and the eyes (cut out of
// the body by a mask in the source) as their own paths in --bot-eyes. Run after adding an icon: node scripts/agent-icons.mjs
// and add its name to SHAPES in internal/web/static/js/bot-logic.js (a test compares them).
import { readdirSync, readFileSync, writeFileSync } from "node:fs";

const dir = new URL("../assets/agents-icons/", import.meta.url);
// group: the <g transform><path>...</g> inside an element, without spaces between the tags
const group = (text, file) => {
  const m = /<g transform="([^"]+)">\s*((?:<path d="[^"]+"\/>\s*)+)<\/g>/.exec(text);
  if (!m) throw new Error(`${file}: not the expected shape`);
  return (style) => `<g transform="${m[1]}" ${style}>${m[2].replace(/>\s+/g, ">")}</g>`;
};
const symbols = readdirSync(dir).filter((f) => /^\d+-[a-z-]+\.svg$/.test(f)).sort().map((file) => {
  const text = readFileSync(new URL(file, dir), "utf8");
  const eyes = group(text.slice(text.indexOf('class="bot-eyes"'), text.indexOf("</mask>")), file);
  const body = group(text.slice(text.indexOf('class="bot-body"')), file);
  return `<symbol id="bot-${file.replace(/^\d+-|\.svg$/g, "")}" viewBox="0 0 100 100">${body('fill="currentColor"')}${eyes('style="fill:var(--bot-eyes)"')}</symbol>`;
});
writeFileSync(new URL("../internal/web/static/agent-shapes.svg", import.meta.url),
  `<svg xmlns="http://www.w3.org/2000/svg">\n${symbols.join("\n")}\n</svg>\n`);
console.log(`${symbols.length} shapes`);
