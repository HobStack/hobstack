// Tests for the assistant's name and avatar. Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { DEFAULT_AVATAR, parsePersona, samePersona, changedFields, followSaved, shownPersona } from "../../internal/web/static/js/persona-logic.js";
import { parseBot } from "../../internal/web/static/js/bot-logic.js";

test("no persona is Raphael with the default avatar", () => {
  const kai = { name: "Raphael", avatar: "", bot: parseBot(DEFAULT_AVATAR) };
  assert.ok(kai.bot);
  assert.deepEqual(parsePersona(null), kai);
  assert.deepEqual(parsePersona({ name: "  ", avatar: "x" }), kai);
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

test("changedFields: only what the user edited is sent", () => {
  const saved = { name: "Ada", persona: "Be brief." };
  assert.deepEqual(changedFields(saved, " Ada ", "Be brief.\n"), {});
  assert.deepEqual(changedFields(saved, "Ada", "Be kind."), { persona: "Be kind." });
  assert.deepEqual(changedFields({}, "Ada", ""), { name: "Ada" });
  assert.deepEqual(changedFields(saved, "", "Be brief."), { name: "" });
});

test("shownPersona: the default text until the user has their own; untouched, nothing is sent", () => {
  assert.equal(shownPersona({ persona: "" }, "Calm."), "Calm.");
  assert.equal(shownPersona({ persona: "Mine." }, "Calm."), "Mine.");
  assert.deepEqual(changedFields({ persona: "" }, "", "Calm.", "Calm."), {});
  assert.deepEqual(changedFields({ persona: "" }, "", "Calm. Brief.", "Calm."), { persona: "Calm. Brief." });
  assert.deepEqual(changedFields({ persona: "Mine." }, "", "", "Calm."), { persona: "" });
});

test("followSaved: an untouched field takes the new value, an edited one stays", () => {
  assert.equal(followSaved("", "", "Ada"), "Ada");
  assert.equal(followSaved(" Old ", "Old", "New"), "New");
  assert.equal(followSaved("my draft", "Old", "New"), "my draft");
  assert.equal(followSaved("Old ", "Old", "Old"), "Old "); // nothing changed: the space being typed stays
});
