// md-block-logic.js: how md.js draws a ``` block, and the tables it finds (pure, tested in scripts/jstest/md-block.test.mjs).
import { splitRow } from "./md-doc-logic.js";

const ADD = /^\+(\s|$)/;
const DEL = /^-(\s|$)/;

// isDiffBlock: whether a ``` block is a diff (drawn with added / removed lines) rather than code or text.
// ```diff / ```patch always are; an unlabelled block only with a hunk header (@@ ... @@) or with both added and removed
// lines, so a plain list ("- one", "- two") inside a block stays text (and keeps its Copy button). Any other label is code.
export function isDiffBlock(tag, lines) {
  if (tag === "diff" || tag === "patch") return true;
  if (tag) return false;
  if (lines.some((l) => /^@@ .* @@/.test(l))) return true;
  return lines.some((l) => ADD.test(l)) && lines.some((l) => DEL.test(l));
}

const RULE = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/; // |---|:--:|
const NUMBER = /^[~≈<>+\-−±]?\s*[$€£]?\s*\d[\d.,\s]*\s*(%|[$€£]|[a-zA-Z]{1,4})?$/; // 62, ~2.443 $, 15%, 3 min
const cellsOf = (line) => splitRow(line).map((c) => c.trim());
const bare = (c) => c.replace(/\*\*|`/g, "").trim();

// tableAt: the table that starts at line i, or null: a row with |, a |---| line with as many cells, then rows until one
// without a |. -> {head, rows: cells as text, align: "left" | "center" | "right" per column, next: the line after it}.
// Without a : in the |---| line, a column of numbers goes to the right.
export function tableAt(lines, i) {
  if (!lines[i]?.includes("|") || !lines[i + 1]?.includes("|") || !RULE.test(lines[i + 1])) return null;
  const head = cellsOf(lines[i]), rule = splitRow(lines[i + 1]);
  if (head.length !== rule.length) return null;
  const rows = [];
  let next = i + 2;
  while (next < lines.length && lines[next].trim() && lines[next].includes("|")) {
    const cells = cellsOf(lines[next++]).slice(0, head.length);
    while (cells.length < head.length) cells.push("");
    rows.push(cells);
  }
  const align = rule.map((c, n) => {
    const r = c.trim();
    if (r.endsWith(":")) return r.startsWith(":") ? "center" : "right";
    if (r.startsWith(":")) return "left";
    const filled = rows.map((x) => bare(x[n])).filter((x) => x && x !== "-" && x !== "—");
    return filled.length && filled.every((x) => NUMBER.test(x)) ? "right" : "left";
  });
  return { head, rows, align, next };
}
