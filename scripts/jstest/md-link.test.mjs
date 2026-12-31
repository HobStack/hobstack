// Tests for the links in agents' texts (md-link-logic.js). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { LINK, linkTarget, openTargets, splitWeb } from "../../internal/web/static/js/md-link-logic.js";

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

test("a bare web address is a link, without the sentence's punctuation", () => {
  assert.deepEqual(splitWeb("Site: https://d2lang.com"), ["Site: ", { url: "https://d2lang.com" }]);
  assert.deepEqual(splitWeb("See https://a.dev/x?q=1&b=2#top, then (http://b.dev/y)."), ["See ", { url: "https://a.dev/x?q=1&b=2#top" }, ", then (", { url: "http://b.dev/y" }, ")."]);
  assert.deepEqual(splitWeb("https://en.wikipedia.org/wiki/Go_(game)!"), [{ url: "https://en.wikipedia.org/wiki/Go_(game)" }, "!"]);
  assert.deepEqual(splitWeb("http://127.0.0.1:7777/#/p/1"), [{ url: "http://127.0.0.1:7777/#/p/1" }]);
  assert.deepEqual(splitWeb("**https://a.dev**"), ["**", { url: "https://a.dev" }, "**"]);
  assert.deepEqual(splitWeb("javascript:alert(1) https:// ftp://x.y no"), ["javascript:alert(1) https:// ftp://x.y no"]);
});

test("a whole path may have spaces", () => {
  assert.deepEqual(read("see [clip](/Users/a/AI Dashboard/clip (2).mp4) now")[1], { path: "/Users/a/AI Dashboard/clip (2).mp4" });
  assert.deepEqual(read('[clip](~/My Files/a.md "title") and (x)')[1], { path: "~/My Files/a.md" });
});

test("a command that only opens something is a link", () => {
  assert.deepEqual(openTargets('open "/Users/a/AI Dashboard/out/hero2.mp4"'), [{ path: "/Users/a/AI Dashboard/out/hero2.mp4", name: "hero2.mp4" }]);
  assert.deepEqual(openTargets("$ open http://localhost:5181/home-c.html\nopen ~/My\\ Files/a.png\n"), [{ url: "http://localhost:5181/home-c.html" }, { path: "~/My Files/a.png", name: "a.png" }]);
  assert.deepEqual(openTargets('start "" "C:\\x y\\a.pdf"'), [{ path: "C:\\x y\\a.pdf", name: "a.pdf" }]);
  assert.deepEqual(openTargets("open file:///Users/a/b%20c.png"), [{ path: "/Users/a/b c.png", name: "b c.png" }]);
  for (const t of ["", "open -a Safari", "open Safari", 'open "$HOME/a.png"', "open a.png && rm b", "npm run dev", "open /a/b.png\nnpm test", "start npm", "open"]) assert.equal(openTargets(t), null, t);
});
