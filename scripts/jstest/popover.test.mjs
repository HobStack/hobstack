// Tests for where the top bar's panels open (popover-logic.js). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { leftPlace, panelPlace } from "../../internal/web/static/js/popover-logic.js";

const win = { width: 1440, height: 900 };
const rect = (left, top, w, h) => ({ left, top, right: left + w, bottom: top + h });

test("in the sidebar the panel opens at its right, whole on the screen", () => {
  assert.deepEqual(panelPlace(rect(15, 844, 50, 42), { width: 320, height: 200 }, win, true), { left: 77, top: 692 });
  assert.deepEqual(panelPlace(rect(15, 120, 50, 42), { width: 420, height: 300 }, win, true), { left: 77, top: 120 });
  assert.equal(panelPlace(rect(15, 844, 50, 42), { width: 320, height: 2000 }, win, true).top, 8);
});

test("on the top bar it opens under the button, its right edge on the button's", () => {
  assert.deepEqual(panelPlace(rect(1360, 10, 34, 30), { width: 320, height: 200 }, win, false), { left: 1074, top: 46 });
  assert.equal(panelPlace(rect(100, 10, 34, 30), { width: 320, height: 200 }, win, false).left, 8);
});

test("the work strip's popup: at the left of its button, moved up until it fits, never over the top bar", () => {
  const win = { width: 1440, height: 860 };
  assert.deepEqual(leftPlace({ left: 1390, top: 200 }, 300, win), { right: 62, top: 200 });
  assert.equal(leftPlace({ left: 1390, top: 700 }, 300, win).top, 548);
  assert.equal(leftPlace({ left: 1390, top: 700 }, 2000, win, 121).top, 121);
});
