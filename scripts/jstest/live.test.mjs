import { test } from "node:test";
import assert from "node:assert/strict";
import { toolName, liveTool } from "../../internal/web/static/js/live-logic.js";

test("toolName strips Claude and OpenCode MCP prefixes", () => {
  assert.equal(toolName("mcp__team__create_task"), "team: create_task");
  assert.equal(toolName("team_create_task"), "team: create_task");
  assert.equal(toolName("Edit"), "Edit");
});

test("liveTool reads Claude and OpenCode events", () => {
  const claude = liveTool({ type: "assistant", message: { content: [{ type: "tool_use", name: "Edit", input: { file_path: "a.go" } }] } });
  assert.equal(claude.name, "Edit");
  const oc = liveTool({ type: "tool_use", part: { tool: "edit", state: { input: { filePath: "a.go" } } } });
  assert.equal(oc.name, "edit");
  assert.equal(liveTool({ type: "text", part: { text: "hi" } }), null);
});
