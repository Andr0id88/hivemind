// The Library's "Share this skill" wording names every agent whose folder a
// share can write, Gemini's conditional ~/.gemini link included.
import { test } from "node:test";
import assert from "node:assert/strict";
import { shareSkillText } from "../src/lib/share-skill.ts";
import { AGENTS } from "../src/lib/agents.ts";

test("names every agent and says when Gemini is linked", () => {
  const t = shareSkillText();
  for (const a of AGENTS) assert.ok(t.body.includes(a.name), `${a.name} missing from: ${t.body}`);
  assert.match(t.body, /~\/\.gemini\/config\/skills/);
  assert.match(t.body, /only when that folder exists/);
  assert.equal(t.button, "Share with every agent");
  assert.ok(!/all three/.test(t.body + t.button));
  assert.ok(!/—/.test(t.body + t.button), "no em dashes");
});
