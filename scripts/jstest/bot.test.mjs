// Tests for the agents' avatars (bot-logic.js). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { SHAPES, SOFT_COLORS, BODY_COLORS, EYE_COLORS, parseBot, botValue, eyesFor, nextShape, faint, rgbOf } from "../../internal/web/static/js/bot-logic.js";
import { parsePersona, samePersona } from "../../internal/web/static/js/persona-logic.js";

test("the shapes offered are the ones in the sprite", () => {
  const sprite = readFileSync(new URL("../../internal/web/static/agent-shapes.svg", import.meta.url), "utf8");
  for (const kind of ["bot", "eyes", "happy", "shut", "wow", "hey", "mad", "dizzy", "ask", "hurt"]) assert.deepEqual([...sprite.matchAll(new RegExp(`<symbol id="${kind}-([a-z-]+)"`, "g"))].map((m) => m[1]), SHAPES);
  assert.ok(!sprite.includes("NaN"));
});

test("a value reads back; anything else is no avatar", () => {
  const bot = { shape: "fox", body: "#ffb340", eyes: "#14171c" };
  assert.equal(botValue(bot), "bot:fox:#ffb340:#14171c");
  assert.deepEqual(parseBot(botValue(bot)), bot);
  assert.equal(parseBot("bot:my-0123456789ab:#ffb340:#14171c").shape, "my-0123456789ab");
  assert.equal(parseBot("bot:my-01:#ffb340:#14171c"), null);
  for (const v of ["", null, 7, "fox", "bot:nope:#ffb340:#14171c", "bot:fox:red:#14171c", "bot:fox:#ffb340", "bot:fox:#ffb340:#14171c;x", "image:0123456789abcdef.png"]) {
    assert.equal(parseBot(v), null, String(v));
  }
});

test("every offered color is a valid one", () => {
  for (const c of [...SOFT_COLORS, ...BODY_COLORS, ...EYE_COLORS]) assert.match(c, /^#[0-9a-f]{6}$/);
});

test("the recommended bodies: dark eyes, seen on the dark page, the ones the server gives a new lead", () => {
  for (const c of SOFT_COLORS) { assert.equal(eyesFor(c), "#14171c"); assert.equal(faint(rgbOf(c), rgbOf("#14171c")), false); }
  const go = readFileSync(new URL("../../internal/avatars/avatars.go", import.meta.url), "utf8");
  assert.deepEqual(JSON.parse("[" + /leadBodies = \[\]string\{(.*)\}/.exec(go)[1] + "]"), SOFT_COLORS);
});

test("the eyes proposed for a body can be seen on it", () => {
  assert.equal(eyesFor("#ffffff"), "#14171c");
  assert.equal(eyesFor("#ffb340"), "#14171c");
  assert.equal(eyesFor("#101010"), "#ffffff");
  assert.equal(eyesFor("#1f3a8a"), "#ffffff");
});

test("the arrows walk the grid of shapes and stop at its ends", () => {
  assert.equal(nextShape(0, "ArrowRight", 9, 36), 1);
  assert.equal(nextShape(0, "ArrowLeft", 9, 36), 0);
  assert.equal(nextShape(3, "ArrowDown", 9, 36), 12);
  assert.equal(nextShape(30, "ArrowDown", 9, 36), 30);
  assert.equal(nextShape(12, "ArrowUp", 9, 36), 3);
  assert.equal(nextShape(5, "x", 9, 36), -1);
});

test("the assistant can have one too", () => {
  const p = parsePersona({ avatar: "bot:owl:#8c9eff:#ffffff" });
  assert.equal(p.avatar, "");
  assert.deepEqual(p.bot, { shape: "owl", body: "#8c9eff", eyes: "#ffffff" });
  assert.ok(!samePersona(p, parsePersona({})));
  assert.ok(!samePersona(p, parsePersona({ avatar: "bot:owl:#8c9eff:#000000" })));
  assert.ok(samePersona(p, parsePersona({ avatar: "bot:owl:#8c9eff:#ffffff" })));
});

test("faint: a body the page would hide", () => {
  const dark = rgbOf("#1b1f26"), light = rgbOf("#fff8f0");
  assert.equal(faint(rgbOf("#000000"), dark), true);
  assert.equal(faint(rgbOf("#ffb340"), dark), false);
  assert.equal(faint(rgbOf("#ffffff"), light), true);
  assert.equal(faint(rgbOf("#000000"), light), false);
});
