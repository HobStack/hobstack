import { test } from "node:test";
import assert from "node:assert/strict";
import { CUSTOM_MODEL, groupModels, pickerChoice, resolvedModel } from "../../internal/web/static/js/opencode-models-logic.js";

test("groupModels groups by provider and drops duplicates", () => {
  const groups = groupModels([
    { id: "opencode/big-pickle", provider: "opencode" },
    "xai/grok-4",
    { id: "opencode/big-pickle", provider: "opencode" },
    "opencode/deepseek-v4.1-flash-free",
    "openrouter/anthropic/claude-sonnet-5.5",
  ]);
  assert.deepEqual(groups.map((g) => g.provider), ["opencode", "xai", "openrouter"]);
  assert.deepEqual(groups[0].models, ["opencode/big-pickle", "opencode/deepseek-v4.1-flash-free"]);
  assert.deepEqual(groups[2].models, ["openrouter/anthropic/claude-sonnet-5.5"]);
});

test("pickerChoice keeps a listed model and falls back to Custom", () => {
  const models = [{ id: "opencode/big-pickle" }, { id: "xai/grok-4" }];
  assert.equal(pickerChoice(models, "xai/grok-4"), "xai/grok-4");
  assert.equal(pickerChoice(models, "ollama/llama3.2"), CUSTOM_MODEL);
  assert.equal(pickerChoice(models, ""), "opencode/big-pickle");
  assert.equal(pickerChoice([], "custom/one"), CUSTOM_MODEL);
  assert.equal(pickerChoice([], ""), CUSTOM_MODEL);
});

test("resolvedModel reads the custom field only for Custom", () => {
  assert.equal(resolvedModel("xai/grok-4", "ignored"), "xai/grok-4");
  assert.equal(resolvedModel(CUSTOM_MODEL, "  ollama/llama3.2  "), "ollama/llama3.2");
  assert.equal(resolvedModel(CUSTOM_MODEL, ""), "");
});
