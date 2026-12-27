// Tests for the assistant's name and avatar. Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { parsePersona, samePersona } from "../../internal/web/static/js/persona-logic.js";

test("no persona is Kai with the star", () => {
  assert.deepEqual(parsePersona(null), { name: "Kai", avatar: "" });
  assert.deepEqual(parsePersona({ name: "  ", avatar: "x" }), { name: "Kai", avatar: "" });
});

test("the name as it is, the avatar only from its own route", () => {
  assert.deepEqual(parsePersona({ name: "Ștefan <b>", avatar: "image:0123456789abcdef.png" }), { name: "Ștefan <b>", avatar: "/api/assistant/avatar/0123456789abcdef.png" });
  assert.equal(parsePersona({ avatar: "image:../../x.png" }).avatar, "");
  assert.equal(parsePersona({ avatar: 7 }).avatar, "");
});

test("samePersona", () => {
  assert.ok(samePersona({ name: "A", avatar: "" }, { name: "A", avatar: "" }));
  assert.ok(!samePersona({ name: "A", avatar: "" }, { name: "B", avatar: "" }));
  assert.ok(!samePersona({ name: "A", avatar: "" }, { name: "A", avatar: "/x" }));
});
