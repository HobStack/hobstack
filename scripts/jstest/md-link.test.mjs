// Tests for the links in agents' texts (md-link-logic.js). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { LINK, linkTarget } from "../../internal/web/static/js/md-link-logic.js";

const read = (text) => { const m = LINK.exec(text); return m && [m[1], linkTarget(m[1], m[2])]; };

test("a file link shows its name and keeps the path", () => {
  assert.deepEqual(read("Cover: [cover@2x.png](file:///Users/a/docs/cover@2x.png) ok"), ["cover@2x.png", { path: "/Users/a/docs/cover@2x.png" }]);
  assert.deepEqual(read("[a b](file:///Users/a/a%20b.png)")[1], { path: "/Users/a/a b.png" });
  assert.deepEqual(read("[a](file:///C:/x/a.png)")[1], { path: "C:/x/a.png" });
  assert.deepEqual(read("[a](</Users/a/my file.md>)")[1], { path: "/Users/a/my file.md" });
  assert.deepEqual(read("![shot](./docs/shot (1).png)"), null); // a space needs < >
  assert.deepEqual(read("[a](docs/shot(1).png)")[1], { path: "docs/shot(1).png" });
  assert.deepEqual(read("[tools](internal/tools.go#L42-L50)")[1], { path: "internal/tools.go:42-50" });
  assert.deepEqual(read("[`README.md`](README.md)")[1], { path: "README.md" });
});

test("a web link keeps its address", () => {
  assert.deepEqual(read("see [the docs](https://a.dev/x_(y)?q=1).")[1], { url: "https://a.dev/x_(y)?q=1" });
});

test("anything else stays as written", () => {
  assert.equal(read("list[i](x)")[1], null);
  assert.equal(read("handlers[k](ev.data)")[1], null);
  assert.equal(read("[Hooks](#/p/3/hooks)")[1], null);
  assert.equal(read("[x](javascript:alert(1))")[1], null);
  assert.equal(read("- [ ] a task"), null);
});
