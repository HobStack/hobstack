import { test } from "node:test";
import assert from "node:assert/strict";
import { ownState, ownSections, missingKeys, changingTools } from "../../internal/web/static/js/own-logic.js";

const mcp = (extra) => ({ id: 1, kind: "mcp", name: "gitea", on: true, own: false, secrets: [], signIn: null, tools: [], toolsError: "", checked: true, ...extra });
const read = { name: "list", reads: true, allowed: false }, write = { name: "create", reads: false, allowed: false };

test("the state says what stands in the way first", () => {
  assert.equal(ownState(mcp({ on: false })), null);
  assert.equal(ownState({ ...mcp(), kind: "skill" }), null);
  const key = { name: "TOKEN", set: false, global: false };
  assert.deepEqual(ownState(mcp({ secrets: [key], toolsError: "x" })), { text: "Needs its key", tone: "wait" });
  assert.equal(ownState(mcp({ secrets: [key, key] })).text, "Needs its keys");
  assert.deepEqual(missingKeys(mcp({ secrets: [{ ...key, global: true }] })), []);
  assert.deepEqual(ownState(mcp({ signIn: { connected: false } })), { text: "Needs a sign-in", tone: "wait" });
  assert.deepEqual(ownState(mcp({ toolsError: "no answer" })), { text: "no answer", tone: "bad" });
  assert.equal(ownState(mcp({ checked: false })).text, "Reading its tools…");
});

test("the state counts the tools it may use", () => {
  assert.equal(ownState(mcp({ tools: [read, write] })).text, "Only reads · 1 of 2 tools");
  assert.equal(ownState(mcp({ tools: [read, { ...write, allowed: true }] })).text, "2 of 2 tools");
  assert.equal(ownState(mcp()).text, "It has no tools");
  assert.deepEqual(changingTools(mcp({ tools: [read, write] })), [write]);
});

test("its own first, then what is on", () => {
  const list = [mcp({ name: "b", on: false }), mcp({ name: "c" }), mcp({ name: "z", own: true, on: false }), { ...mcp(), kind: "skill", name: "s" }];
  const out = ownSections(list);
  assert.deepEqual(out.mcp.map((x) => x.name), ["z", "c", "b"]);
  assert.deepEqual(out.skill.map((x) => x.name), ["s"]);
});
