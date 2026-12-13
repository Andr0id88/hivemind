// Unit tests for which partner the Agent menu offers first.
import { test } from "node:test";
import assert from "node:assert/strict";
import { manualLast, partnerOrder, readsPane } from "../src/lib/partners.ts";
import { isManual } from "../src/lib/agents.ts";

test("another vendor first, a manual agent last", () => {
  assert.deepEqual(partnerOrder("claude"), ["codex", "copilot", "gemini", "opencode"]);
  assert.deepEqual(partnerOrder("codex"), ["claude", "copilot", "gemini", "opencode"]);
  assert.deepEqual(partnerOrder("copilot"), ["claude", "codex", "gemini", "opencode"]);
  assert.deepEqual(partnerOrder("gemini"), ["claude", "codex", "copilot", "opencode"]);
  assert.deepEqual(partnerOrder("opencode"), ["claude", "codex", "copilot", "gemini"]);
});

test("from something that is not an agent, every agent", () => {
  assert.deepEqual(partnerOrder("shell"), ["claude", "codex", "copilot", "gemini", "opencode"]);
});

test("a manual agent is offered but never pre-selected while another partner exists", () => {
  for (const from of ["claude", "codex", "copilot", "gemini", "shell"]) {
    const order = partnerOrder(from);
    assert.ok(order.includes("opencode"), from);
    assert.equal(isManual(order[0]), false, from);
    const first = order.findIndex(isManual);
    assert.ok(order.slice(first).every(isManual), `${from}: manual agents after every other partner`);
  }
  assert.equal(isManual("opencode"), true);
  assert.equal(isManual("claude"), false);
  assert.equal(isManual("not-an-agent"), false);
});

test("manual partners sort last, keeping the order otherwise; only manual ones left, a manual one comes first", () => {
  assert.deepEqual(manualLast(["opencode", "claude", "codex"]), ["claude", "codex", "opencode"]);
  assert.deepEqual(manualLast(["codex", "claude"]), ["codex", "claude"]);
  assert.deepEqual(manualLast(["opencode"]), ["opencode"]);
});

test("the menu reads the active pane once, when it opens, not when it moves to the partner picker", () => {
  assert.equal(readsPane("", "menu"), true);
  assert.equal(readsPane("", "opinion"), true, "opened straight at an action");
  assert.equal(readsPane("menu", "opinion"), false);
  assert.equal(readsPane("opinion", "menu"), false, "Esc back to the menu");
  assert.equal(readsPane("menu", ""), false, "closing");
});
