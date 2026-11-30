// Unit tests for which partner the Agent menu offers first.
import { test } from "node:test";
import assert from "node:assert/strict";
import { partnerOrder, readsPane } from "../src/lib/partners.ts";

test("another vendor first", () => {
  assert.deepEqual(partnerOrder("claude"), ["codex", "copilot", "gemini"]);
  assert.deepEqual(partnerOrder("codex"), ["claude", "copilot", "gemini"]);
  assert.deepEqual(partnerOrder("copilot"), ["claude", "codex", "gemini"]);
  assert.deepEqual(partnerOrder("gemini"), ["claude", "codex", "copilot"]);
});

test("from something that is not an agent, every agent", () => {
  assert.deepEqual(partnerOrder("shell"), ["claude", "codex", "copilot", "gemini"]);
});

test("the menu reads the active pane once, when it opens, not when it moves to the partner picker", () => {
  assert.equal(readsPane("", "menu"), true);
  assert.equal(readsPane("", "opinion"), true, "opened straight at an action");
  assert.equal(readsPane("menu", "opinion"), false);
  assert.equal(readsPane("opinion", "menu"), false, "Esc back to the menu");
  assert.equal(readsPane("menu", ""), false, "closing");
});
