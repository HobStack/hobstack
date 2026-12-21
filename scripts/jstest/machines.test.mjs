// Tests for the machines' pure helpers. Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { stateText, dotClass, actions, checkInput } from "../../internal/web/static/js/machines-logic.js";

test("state texts", () => {
  assert.equal(stateText({ state: "connected", version: "v1.9.0" }), "Connected · v1.9.0");
  assert.equal(stateText({ state: "connected" }), "Connected");
  assert.equal(stateText({ state: "noapp" }), "HobStack is not running there");
  assert.equal(stateText({ state: "off" }), "Not connected");
});

test("dots", () => {
  assert.equal(dotClass("connected"), "ok");
  assert.equal(dotClass("failed"), "bad");
  assert.equal(dotClass("whatever"), "off");
});

test("actions per state", () => {
  assert.deepEqual(actions({ state: "connected" }), ["open", "disconnect"]);
  assert.deepEqual(actions({ state: "noapp" }), ["start", "disconnect"]);
  assert.deepEqual(actions({ state: "off" }), ["connect"]);
  assert.deepEqual(actions({ state: "failed" }), ["disconnect", "retry"]);
});

test("input checks", () => {
  assert.equal(checkInput({ name: "Box", target: "me@box", remotePort: "" }), "");
  assert.match(checkInput({ name: "", target: "-oProxyCommand=x" }), /Name.*"-"/);
  assert.match(checkInput({ name: "A", target: "a b" }), /without spaces/);
  assert.match(checkInput({ name: "A", target: "a", remotePort: "70000" }), /Remote port/);
});
