// Unit tests for the agents a new team is offered and starts with.
import { test } from "node:test";
import assert from "node:assert/strict";
import { defaultMembers, teamAgents } from "../src/lib/team-members.ts";

test("a manual agent is not offered for a team", () => {
  assert.deepEqual(teamAgents().map((a) => a.id), ["claude", "codex", "copilot", "gemini"]);
});

test("the reviewer is another detected agent, never a manual one", () => {
  const m = defaultMembers(["claude", "opencode", "codex"], "claude");
  assert.deepEqual(m.map((x) => x.agent), ["claude", "codex", "claude"]);
  assert.deepEqual(m.map((x) => x.role), ["lead", "quality", "experience"]);
});

test("a manual agent as the default agent does not lead a team", () => {
  assert.deepEqual(defaultMembers(["opencode", "codex", "claude"], "opencode").map((x) => x.agent), ["codex", "claude", "codex"]);
  assert.deepEqual(defaultMembers(null, "opencode").map((x) => x.agent), ["claude", "claude", "claude"]);
});

test("only a manual agent detected: the preferred agent leads, the reviewer is the lead", () => {
  assert.deepEqual(defaultMembers(["opencode"], "codex").map((x) => x.agent), ["codex", "codex", "codex"]);
});

test("unchanged for automatic agents", () => {
  assert.deepEqual(defaultMembers(["codex", "claude"], "claude").map((x) => x.agent), ["claude", "codex", "claude"]);
  assert.deepEqual(defaultMembers(["codex"], "claude").map((x) => x.agent), ["codex", "codex", "codex"]);
  assert.deepEqual(defaultMembers(null, "gemini").map((x) => x.agent), ["gemini", "gemini", "gemini"]);
});
