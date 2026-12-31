import { test } from "node:test";
import assert from "node:assert/strict";
import { isDiffBlock, tableAt } from "../../internal/web/static/js/md-block-logic.js";

test("a list inside a block is not a diff", () => {
  assert.equal(isDiffBlock("", ["Smaller things since 1.7:", "", "- The Docker bar says whether the project is up.", "- A comment on a task..."]), false);
});

test("diffs are recognised", () => {
  assert.equal(isDiffBlock("diff", ["- only removed"]), true);
  assert.equal(isDiffBlock("patch", ["x"]), true);
  assert.equal(isDiffBlock("", ["@@ -1,2 +1,2 @@", " a"]), true);
  assert.equal(isDiffBlock("", ["- old line", "+ new line", "  same"]), true);
});

test("a labelled block is code", () => {
  assert.equal(isDiffBlock("md", ["- a", "+ b"]), false);
  assert.equal(isDiffBlock("yaml", ["- item"]), false);
});

test("a table: head, rows, numbers to the right, where it ends", () => {
  const t = tableAt(["| Project | Tasks | Cost |", "|---|---|---|", "| **A** | 62 | ~686 $ |", "| B | 9 | ~2.443 $ |", "", "after"], 0);
  assert.deepEqual(t.head, ["Project", "Tasks", "Cost"]);
  assert.deepEqual(t.rows, [["**A**", "62", "~686 $"], ["B", "9", "~2.443 $"]]);
  assert.deepEqual(t.align, ["left", "right", "right"]);
  assert.equal(t.next, 4);
});

test("a table: its own alignment wins, short rows are filled, long ones cut", () => {
  const t = tableAt(["a | b", ":-- | :-:", "1 |", "2 | x | y"], 0);
  assert.deepEqual(t.align, ["left", "center"]);
  assert.deepEqual(t.rows, [["1", ""], ["2", "x"]]);
});

test("not a table: a | in a sentence, no |---| line yet, another number of cells", () => {
  assert.equal(tableAt(["use a | b", "then c"], 0), null);
  assert.equal(tableAt(["| a | b |"], 0), null);
  assert.equal(tableAt(["| a | b |", "|---|"], 0), null);
});
