import { test } from "node:test";
import assert from "node:assert/strict";
import { opencodeMissing, installLabel, installFailedHidden } from "../../internal/web/static/js/opencode-setup-logic.js";

test("opencodeMissing is true only when the runner is listed and not installed", () => {
  assert.equal(opencodeMissing([{ id: "opencode", installed: false }]), true);
  assert.equal(opencodeMissing([{ id: "opencode", installed: true }]), false);
  assert.equal(opencodeMissing([{ id: "claude", installed: true }]), false);
  assert.equal(opencodeMissing([]), false);
});

test("installLabel follows the installer state", () => {
  assert.equal(installLabel(null), "Install OpenCode");
  assert.equal(installLabel({ running: true }), "Installing…");
  assert.equal(installLabel({ done: true }), "Try again");
  assert.equal(installLabel({}), "Install OpenCode");
});

test("installFailedHidden is false when the installer finished and opencode is still missing", () => {
  assert.equal(installFailedHidden({ found: false, install: { done: true, error: "" } }), false);
  assert.equal(installFailedHidden({ found: true, install: { done: true } }), true);
  assert.equal(installFailedHidden({ found: false, install: { done: true, error: "boom" } }), true);
});
