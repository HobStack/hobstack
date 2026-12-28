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
  assert.deepEqual(actions({ state: "failed" }), ["pair", "disconnect", "retry"]);
});

test("input checks", () => {
  assert.equal(checkInput({ name: "Box", target: "me@box", remotePort: "" }), "");
  assert.match(checkInput({ name: "", target: "-oProxyCommand=x" }), /Name.*"-"/);
  assert.match(checkInput({ name: "A", target: "a b" }), /without spaces/);
  assert.match(checkInput({ name: "A", target: "a", remotePort: "70000" }), /Remote port/);
});

import { remoteProjects, unreachable, projectHref, whereMatches, whereOptions, HERE } from "../../internal/web/static/js/machines-logic.js";

const listings = [
  { machine: { id: "m1", name: "Desk", state: "connected", url: "http://127.0.0.1:7801/" }, data: [{ id: 3, name: "Shop", avatar: "image:x.png", favorite: true }] },
  { machine: { id: "m2", name: "Build", state: "noapp" } },
  { machine: { id: "m3", name: "Lab", state: "connected", url: "http://127.0.0.1:7803/" }, error: "Lab did not answer" },
];

test("remote projects are marked and lose avatar / favorite", () => {
  const r = remoteProjects(listings);
  assert.equal(r.length, 1);
  assert.deepEqual(r[0].remote, { machineId: "m1", machine: "Desk", url: "http://127.0.0.1:7801/" });
  assert.equal(r[0].avatar, "");
  assert.equal(r[0].favorite, false);
  assert.equal(projectHref(r[0]), "#/m/m1/p/3");
  assert.equal(projectHref({ id: 5 }), "#/p/5");
});

test("unreachable machines say why", () => {
  assert.deepEqual(unreachable(listings), [
    { id: "m2", name: "Build", why: "HobStack is not running there" },
    { id: "m3", name: "Lab", why: "Lab did not answer" }]);
});

test("location filter", () => {
  const all = [{ id: 1 }, ...remoteProjects(listings)];
  assert.deepEqual(whereOptions(all), [["", "All", 2], [HERE, "This computer", 1], ["m1", "Desk", 1]]);
  assert.equal(whereMatches(all[0], HERE), true);
  assert.equal(whereMatches(all[1], HERE), false);
  assert.equal(whereMatches(all[1], "m1"), true);
  assert.equal(whereMatches(all[1], ""), true);
});

import { localRoute, parseRemoteRoute, remoteTabId, parseTabId, embedURL, embedMessage } from "../../internal/web/static/js/machines-logic.js";

test("machine routes round-trip", () => {
  assert.equal(localRoute("ab12", "#/p/3/stats"), "#/m/ab12/p/3/stats");
  assert.equal(localRoute("ab12", "#/"), "#/m/ab12");
  assert.deepEqual(parseRemoteRoute("#/m/ab12/p/3/stats"), { mid: "ab12", hash: "#/p/3/stats", pid: 3 });
  assert.deepEqual(parseRemoteRoute("#/m/ab12"), { mid: "ab12", hash: "#/", pid: null });
  assert.equal(parseRemoteRoute("#/mods"), null);
  assert.equal(parseRemoteRoute("#/p/3"), null);
});

test("tab ids", () => {
  assert.equal(remoteTabId("ab12", 3), "ab12:3");
  assert.deepEqual(parseTabId("ab12:3"), { mid: "ab12", pid: 3 });
  assert.equal(parseTabId(3), null);
  assert.equal(parseTabId("x:3"), null);
});

test("embed url and messages", () => {
  assert.equal(embedURL("http://127.0.0.1:7801/", "#/p/3"), "http://127.0.0.1:7801/?embed=1#/p/3");
  const ok = { type: "hobstack-embed", hash: "#/p/3", title: "Shop — HobStack" };
  assert.deepEqual(embedMessage(ok, "http://127.0.0.1:7801", "http://127.0.0.1:7801/"), { hash: "#/p/3", title: "Shop — HobStack" });
  assert.equal(embedMessage(ok, "http://127.0.0.1:7802", "http://127.0.0.1:7801/"), null); // another origin
  assert.equal(embedMessage({ type: "x", hash: "#/" }, "http://127.0.0.1:7801", "http://127.0.0.1:7801/"), null);
  assert.equal(embedMessage({ type: "hobstack-embed", hash: "javascript:1" }, "http://127.0.0.1:7801", "http://127.0.0.1:7801/"), null);
});

import { sshTargets, hereText, actions as rowActions } from "../../internal/web/static/js/machines-logic.js";

test("set up access and the paired key", () => {
  assert.deepEqual(rowActions({ state: "failed" }), ["pair", "disconnect", "retry"]);
  assert.deepEqual(rowActions({ state: "noapp", paired: true }), ["start", "disconnect"]); // signs in with the user's own keys
  assert.deepEqual(rowActions({ state: "noapp" }), ["start", "disconnect"]);
  assert.deepEqual(rowActions({ state: "connected", rePair: true }), ["open", "pair", "disconnect"]);
});

test("this computer's targets and state", () => {
  const here = { user: "ana", addresses: [{ ip: "192.168.1.5", label: "Local network" }, { ip: "100.70.1.2", label: "Tailscale" }] };
  assert.deepEqual(sshTargets(here), [{ target: "ana@192.168.1.5", label: "Local network" }, { target: "ana@100.70.1.2", label: "Tailscale" }]);
  assert.deepEqual(sshTargets({ addresses: [] }), []);
  assert.match(hereText({ listening: true }), /SSH is on/);
  assert.match(hereText({ listening: false }), /SSH is off/);
  assert.match(hereText({ enabling: true }), /Turning SSH on… answer the system's prompt\./);
  assert.equal(hereText({ enabling: true, step: "Starting the SSH service" }), "Turning SSH on… Starting the SSH service.");
  assert.equal(hereText({ disabling: true, listening: true, step: "Stopping the SSH service" }), "Turning SSH off… Stopping the SSH service.");
});

import { categoryOptions } from "../../internal/web/static/js/machines-logic.js";

test("the category filter follows the location", () => {
  const ps = [
    { name: "a", category: "Work" }, { name: "b", category: "" },
    { name: "c", category: "Games", remote: { machineId: "m1" } }, { name: "d", category: "Work", remote: { machineId: "m1" } },
  ];
  assert.deepEqual(categoryOptions(ps, "", "*"), [["*", "All", 4], ["Games", "Games", 1], ["Work", "Work", 2], ["", "Uncategorized", 1]]);
  // This computer: no "Games" (it lives only on m1)
  assert.deepEqual(categoryOptions(ps, "here", "*"), [["*", "All", 2], ["Work", "Work", 1], ["", "Uncategorized", 1]]);
  assert.deepEqual(categoryOptions(ps, "m1", "*"), [["*", "All", 2], ["Games", "Games", 1], ["Work", "Work", 1]]);
  // a location with no category: no filter
  assert.deepEqual(categoryOptions([{ name: "x" }, { name: "y", category: "Work", remote: { machineId: "m1" } }], "here", "*"), []);
});
