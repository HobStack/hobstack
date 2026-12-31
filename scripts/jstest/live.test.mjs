// Tests for what an agent does now, in words (live-logic.js). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { actionText, doingText, lastAction, lastSaid } from "../../internal/web/static/js/live-logic.js";

const bash = (command, description) => actionText("Bash", { command, description });

test("files, the web, the team's tools: a sentence, never a tool's name", () => {
  assert.equal(actionText("Read", { file_path: "/a/app/Services/MobileNotification.php" }), "Reading MobileNotification.php");
  assert.equal(actionText("Read", { file_path: "/a/cover.PNG" }), "Looking at cover.PNG");
  assert.equal(actionText("Edit", { file_path: "C:\\x\\app.js" }), "Changing app.js");
  assert.equal(actionText("WebFetch", { url: "https://www.d2lang.com/tour" }), "Reading d2lang.com");
  assert.equal(actionText("WebFetch", { url: "?" }), "Reading a web page");
  assert.equal(actionText("mcp__team__report_done"), "Writing the report");
  assert.equal(actionText("mcp__team__something_new"), "Working on it");
  assert.equal(actionText("mcp__atlassian-mcp-server__getJiraIssue"), "Using atlassian mcp server");
  assert.equal(actionText("SomethingNew"), "Working on it");
  assert.equal(actionText("ToolSearch", { query: "select:x" }), "");
});

test("a command: what Claude says it is for, else its kind, never the command", () => {
  assert.equal(bash("cat a b", "check where notifications are sent."), "Check where notifications are sent");
  assert.equal(bash("cat app/Services/MobileNotification.php app/Mod"), "Reading files");
  assert.equal(bash("cd \"/a b/c\" && php artisan test --filter=X"), "Running the tests");
  assert.equal(bash("cd x; FOO=1 go test ./..."), "Running the tests");
  assert.equal(bash("npm run build"), "Building the project");
  assert.equal(bash("npm install left-pad"), "Installing packages");
  assert.equal(bash("git diff --stat"), "Looking at the changes");
  assert.equal(bash("git -C x fetch"), "Working with git");
  assert.equal(bash("rg -n latest src"), "Searching the project");
  assert.equal(bash("./x.sh"), "Running a command");
  assert.equal(bash(""), "Running a command");
  assert.equal([...bash("x", "a".repeat(200))].length, 111);
});

test("a message: its last action and its last words", () => {
  const c = [{ type: "text", text: " Let me look. " }, { type: "tool_use", name: "Grep", input: {} }, { type: "tool_use", name: "ToolSearch", input: {} }];
  assert.equal(lastAction(c), "Searching the project");
  assert.equal(lastSaid(c), "Let me look.");
  assert.equal(lastAction([{ type: "text", text: "x" }]), "");
  assert.equal(lastSaid(undefined), "");
  assert.equal(lastSaid([{ type: "text", text: "Ready.\n<replies>push | wait</replies>\n<bubble>a" }]), "Ready.");
});

test("the assistant: a sentence of its own for every tool it has", () => {
  const src = readFileSync(new URL("../../internal/mcp/server_test.go", import.meta.url), "utf8");
  const list = [...src.slice(src.indexOf("func TestAssistantToolsOnly")).split("\nfunc ")[0].matchAll(/"([a-z_,]+)"/g)].filter((m) => m[1].includes(",")).flatMap((m) => m[1].split(",")).filter((n) => /_/.test(n));
  assert.ok(list.includes("do_action") && list.length > 35, String(list));
  for (const name of list) assert.notEqual(actionText("mcp__team__" + name), "Working on it", name);
  assert.equal(doingText({ doing: { name: "WebFetch", input: { url: "https://go.dev/doc" } } }), "Reading go.dev");
  assert.equal(doingText({ doing: { name: "mcp__team__get_project", about: "Payment Service", input: {} } }), "Looking at Payment Service");
  assert.equal(doingText({ doing: { name: "mcp__team__get_project", input: {} } }), "Looking at a project");
  assert.equal(doingText({ doing: { name: "mcp__team__read_help", about: "x", input: {} } }), "Checking the guide");
  assert.equal(doingText({ doing: null }), "");
});
