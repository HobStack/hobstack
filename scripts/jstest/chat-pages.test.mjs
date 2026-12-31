// Tests for a conversation loaded in parts (chat-pages.js chatPager). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { chatPager } from "../../internal/web/static/js/chat-pages.js";

// a chat of n messages (ids 1..n) read in parts of 20; asked = the requests, drawn = the ids on the page
function chat(n, { fail = 0 } = {}) {
  const c = { asked: [], drawn: [] };
  const part = (before) => {
    const ids = Array.from({ length: n }, (_, i) => i + 1).filter((id) => !before || id < before);
    return { messages: ids.slice(-20).map((id) => ({ id })), more: ids.length > 20 };
  };
  c.pager = chatPager({
    fetch: async (before) => { c.asked.push(before); if (fail-- > 0) throw new Error("offline"); return part(before); },
    show: (list) => { c.drawn = list.map((m) => m.id).concat(c.drawn); },
  });
  c.open = () => { const p = part(0); c.drawn = p.messages.map((m) => m.id); c.pager.start(p); };
  return c;
}
const soon = () => new Promise((r) => setTimeout(r));

test("20 are drawn and the 20 before them wait, loaded; drawing those loads the next", async () => {
  const c = chat(70);
  c.open(); await soon();
  assert.deepEqual([c.drawn.length, c.asked], [20, [51]]);
  c.pager.older(); // at once, with no request to wait for
  assert.deepEqual([c.drawn[0], c.drawn.length, c.asked], [31, 40, [51, 31]]);
  await soon();
  c.pager.older(); await soon(); c.pager.older(); await soon(); c.pager.older(); await soon();
  assert.deepEqual(c.drawn, Array.from({ length: 70 }, (_, i) => i + 1));
  assert.deepEqual(c.asked, [51, 31, 11]);
  assert.ok(c.pager.done());
});

test("read faster than it loads: the part is drawn when it comes, once", async () => {
  const c = chat(70);
  c.open(); c.pager.older(); c.pager.older();
  assert.equal(c.drawn.length, 20);
  await soon();
  assert.equal(c.drawn.length, 40);
});

test("a short chat asks for nothing", async () => {
  for (const n of [0, 5, 20]) { const c = chat(n); c.open(); c.pager.older(); await soon(); assert.deepEqual([c.asked, c.drawn.length], [[], n]); }
});

test("a failed request is tried again the next time", async () => {
  const c = chat(30, { fail: 1 });
  c.open(); await soon();
  c.pager.older(); await soon();
  assert.deepEqual([c.asked, c.drawn.length], [[11, 11], 30]);
});

test("isOlder: a change of a message not drawn yet waits with its part", async () => {
  const c = chat(70);
  c.open(); await soon();
  assert.equal(c.pager.isOlder({ id: 60 }), false);
  assert.equal(c.pager.isOlder({ id: 71 }), false);
  assert.equal(c.pager.isOlder({ id: 40 }), true);
  assert.equal(c.pager.isOlder({ id: 3 }), true);
});

test("reach: draws up to a message, and says when it is not in this chat", async () => {
  const c = chat(70);
  c.open();
  assert.equal(await c.pager.reach(5), true);
  assert.equal(c.drawn[0], 1);
  assert.equal(await c.pager.reach(0), false);
  const d = chat(70); d.open();
  assert.equal(await d.pager.reach(65), true);
  assert.equal(d.drawn.length, 20);
});

test("widen: the earlier chats come after the start of this one; a closed pager draws nothing", async () => {
  const c = chat(30);
  c.drawn = [25, 26]; c.pager.start({ messages: [{ id: 25 }, { id: 26 }], more: false });
  assert.ok(c.pager.done());
  c.pager.widen(25); c.pager.older(); await soon();
  assert.equal(c.drawn[0], 5);
  c.pager.close(); c.pager.older(); await soon();
  assert.equal(c.drawn[0], 5);
});
