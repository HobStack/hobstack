import { test } from "node:test";
import assert from "node:assert/strict";
import { isDiffBlock } from "../../internal/web/static/js/md-block-logic.js";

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
