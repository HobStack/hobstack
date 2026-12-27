// md-block-logic.js: how md.js draws a ``` block (pure, tested in scripts/jstest/md-block.test.mjs).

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
