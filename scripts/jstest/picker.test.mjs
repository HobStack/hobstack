// Tests for the searchable list. Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { matchChoices } from "../../internal/web/static/js/picker-logic.js";

const list = [{ id: 0, name: "All projects" }, { id: 1, name: "Mobile-API", role: "" }, { id: 2, name: "Șoseaua Nordului", role: "Backend" }];
const ids = (q) => matchChoices(list, q).map((x) => x.id);

test("an empty search keeps everything, in order", () => assert.deepEqual(ids("  "), [0, 1, 2]));
test("name or role, no case or diacritics", () => {
  assert.deepEqual(ids("api"), [1]);
  assert.deepEqual(ids("sos"), [2]);
  assert.deepEqual(ids("BACK"), [2]);
  assert.deepEqual(ids("zzz"), []);
});
