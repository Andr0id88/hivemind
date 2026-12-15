// Every agent in AGENTS has its frontend pieces: a mark, a colour token
// (used by the hive scene and checked for contrast), a partner order, a New
// terminal choice with its own key, keyboard help and a Hive execution line.
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import { AGENTS, HEADLESS_UNAVAILABLE, headlessMode } from "../src/lib/agents.ts";
import { readLighting } from "../src/lib/hive/materials.ts";
import { partnerOrder } from "../src/lib/partners.ts";
import { agentChoices } from "../src/lib/new-terminal.ts";

const read = (p: string) => fs.readFileSync(new URL(p, import.meta.url), "utf8");
const ids = AGENTS.map((a) => a.id);

test("every agent has a bundled mark", () => {
  const icon = read("../src/lib/ui/AgentIcon.svelte");
  for (const id of ids) {
    assert.ok(fs.existsSync(new URL(`../src/assets/agents/${id}.svg`, import.meta.url)), `${id}.svg`);
    assert.match(icon, new RegExp(`import ${id} from "../../assets/agents/${id}.svg\\?raw"`), `${id} imported`);
    assert.match(icon, new RegExp(`marks: Record<string, string> = \\{[^}]*\\b${id}\\b`), `${id} in marks`);
  }
  const readme = read("../src/assets/agents/README.md");
  for (const id of ids) assert.ok(readme.includes(`\`${id}.svg\``), `${id}.svg described in the README`);
});

test("every agent has a colour token, checked for contrast", () => {
  const tokens = read("../src/styles/tokens.css"), contrast = read("./contrast.mjs");
  for (const id of ids) {
    assert.match(tokens, new RegExp(`--agent-${id}: #[0-9a-f]{6};`), `--agent-${id}`);
    assert.ok(contrast.includes(`"agent-${id}"`), `contrast.mjs checks agent-${id}`);
  }
  assert.match(tokens, /--agent-gemini: #4285f4;/);
  const colours = new Map(Array.from(tokens.matchAll(/(--[\w-]+):\s*(#[0-9a-f]{6});/g), m => [m[1], m[2]]));
  const ink = readLighting({ getPropertyValue: key => colours.get(key) ?? "" });
  for (const id of ids) {
    assert.equal(ink.agent(id), colours.get("--hive-" + id) ?? colours.get("--agent-" + id), id);
    assert.notEqual(ink.agent(id), ink.ice, "recognised agents have individual colours");
  }
  assert.equal(ink.agent("unknown"), ink.ice);
});

test("the Agent menu offers every other agent, another vendor first, a manual one last", () => {
  for (const id of ids) {
    const order = partnerOrder(id);
    assert.deepEqual([...order].sort(), ids.filter((x) => x !== id).sort(), id);
  }
  assert.deepEqual(partnerOrder("claude"), ["codex", "copilot", "gemini", "opencode"]);
  assert.deepEqual(partnerOrder("gemini"), ["claude", "codex", "copilot", "opencode"]);
  assert.deepEqual(partnerOrder("opencode"), ["claude", "codex", "copilot", "gemini"]);
  assert.deepEqual(partnerOrder("shell"), ids);
});

test("New terminal offers every agent in order with its own key, and help lists them", () => {
  assert.deepEqual(agentChoices.map((c) => c.value), [...ids, "shell"]);
  const keys = agentChoices.map((c) => c.key);
  assert.equal(new Set(keys).size, keys.length, "keys are unique");
  // Other single keys the dialog uses: placements, find, model, name, navigation.
  for (const k of keys) assert.ok(!"wrdtfmnhl".includes(k), `${k} is free in the dialog`);
  assert.equal(agentChoices.find((c) => c.value === "gemini")?.key, "g");
  const help = read("../src/lib/Help.svelte");
  assert.ok(help.includes(`["Agent: Claude Code, Codex, Copilot CLI, Gemini, opencode, Shell", ["c", "x", "p", "g", "o", "s"]]`));
  assert.ok(read("../../docs/keyboard.md").includes("| New terminal popup | `c` / `x` / `p` / `g` / `o` / `s` | Agent: Claude Code, Codex, Copilot CLI, Gemini, opencode, Shell |"));
});

test("the Hive execution line is a flag line or the declared reason", () => {
  for (const id of ids) {
    const why = HEADLESS_UNAVAILABLE[id];
    if (why) assert.equal(headlessMode(id), `No read-only run: ${why}.`);
    else assert.match(headlessMode(id), new RegExp(`^${id} `));
  }
});
