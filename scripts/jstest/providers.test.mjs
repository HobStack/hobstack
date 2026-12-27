import { test } from "node:test";
import assert from "node:assert/strict";
import { canConnect, connectedLabel, providerKind } from "../../internal/web/static/js/providers-logic.js";

test("providerKind distinguishes key, Ollama URL, and custom", () => {
  assert.equal(providerKind({ id: "xai", needsKey: true }), "key");
  assert.equal(providerKind({ id: "ollama", needsUrl: true }), "url");
  assert.equal(providerKind({ id: "acme", custom: true, needsUrl: true }), "custom");
});

test("canConnect requires a key, allows Ollama without one, and checks custom fields", () => {
  assert.equal(canConnect("key", { key: "" }), false);
  assert.equal(canConnect("key", { key: "sk-test" }), true);
  assert.equal(canConnect("url", {}), true);
  assert.equal(canConnect("custom", { id: "acme", baseUrl: "https://llm.example/v1", model: "qwen" }), true);
  assert.equal(canConnect("custom", { id: "Acme", baseUrl: "https://llm.example/v1", model: "qwen" }), false);
});

test("connectedLabel never includes a secret", () => {
  assert.equal(connectedLabel({ connected: false }), "Not connected");
  assert.equal(connectedLabel({ connected: true, label: "API key" }), "Connected · API key");
});
