import test from "node:test";
import assert from "node:assert/strict";
import { headlessMode, headlessOptions, HEADLESS_UNAVAILABLE, AGENTS } from "../src/lib/agents.ts";

test("headless pickers list every agent and disable Gemini with its reason", () => {
  const opts = headlessOptions();
  assert.deepEqual(opts.map((o) => o.value), AGENTS.map((a) => a.id));
  const agy = opts.find((o) => o.value === "gemini")!;
  assert.equal(agy.disabled, true);
  assert.ok(agy.label.includes(HEADLESS_UNAVAILABLE.gemini));
  assert.ok(!agy.label.includes("—"));
  for (const o of opts.filter((o) => o.value !== "gemini")) assert.ok(!o.disabled);
});

test("Reviewer and Drafting agent pickers disable Gemini with the exact reason", () => {
  const reason = "Gemini cannot be limited to read-only runs (its MCP servers cannot be turned off per run)";
  const reviewer = headlessOptions("codex"); // TaskDetail Reviewer: the author is left out
  assert.ok(!reviewer.some((o) => o.value === "codex"));
  const drafting = headlessOptions(); // IssueBoard Drafting agent
  for (const opts of [reviewer, drafting]) {
    const agy = opts.find((o) => o.value === "gemini")!;
    assert.equal(agy.disabled, true);
    assert.ok(agy.label.includes(reason));
  }
});

test("OpenCode is an explicit read-only choice with isolated configuration", () => {
  assert.match(headlessMode("opencode"), /--standalone --agent hivemind-readonly/);
  assert.equal(headlessOptions().find(o => o.value === "opencode")?.disabled, undefined);
});
