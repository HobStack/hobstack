// Tests for when a conversation stays at its end (chat-end.js afterScroll). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { afterScroll, showsDown } from "../../internal/web/static/js/chat-end.js";

const at = (top, height = 2000, view = 500) => ({ top, height, view });

test("moving up in the conversation leaves the end, coming near it takes it back", () => {
  assert.equal(afterScroll(true, at(1500), at(900)), false);
  assert.equal(afterScroll(false, at(900), at(1200)), false);
  assert.equal(afterScroll(false, at(1200), at(1450)), true);
});

test("a taller content or a shorter window is not the user moving", () => {
  assert.equal(afterScroll(true, at(1500), at(1500, 9000)), true);
  assert.equal(afterScroll(true, at(1500), at(1500, 2000, 300)), true);
});

test("moving up while the answer grows still counts", () => {
  assert.equal(afterScroll(true, at(1500), at(1000, 2100)), false);
});

test("the way back down shows only after the user moved up by more than a glance", () => {
  const box = (top) => ({ top, height: 2000, view: 500 });
  assert.equal(showsDown(false, box(900)), true);
  assert.equal(showsDown(false, box(1300)), false); // 200 px from the end
  assert.equal(showsDown(true, box(900)), false); // on its way down, or content that just grew
  assert.equal(showsDown(false, { top: 0, height: 2000, view: 0 }), false); // not on the page
});
