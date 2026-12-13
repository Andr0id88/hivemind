// Unit tests for the model picker's rows, run by make test.
import { test } from "node:test";
import assert from "node:assert/strict";
import { modelRows, modelName } from "../src/lib/models.ts";
import { fuzzy } from "../src/lib/keys/fuzzy.ts";

const choices = [
  { name: "claude-opus-5-5", recent: true },
  { name: "claude-sonnet-5-5", recent: true },
  { name: "opus", recent: false },
  { name: "haiku", recent: false },
];
const names = (q: string) => modelRows(q, choices, "opus", fuzzy).map((r) => r.kind === "model" ? r.name : r.kind === "custom" ? `use:${r.name}` : "default");

test("without a query: the default first, then every model in its order", () => {
  assert.deepEqual(names(""), ["default", "claude-opus-5-5", "claude-sonnet-5-5", "opus", "haiku"]);
});

test("a query narrows fzf-style, best match first", () => {
  assert.deepEqual(names("son"), ["claude-sonnet-5-5", "use:son"]);
  assert.equal(names("op55")[0], "claude-opus-5-5");
});

test("the default row stays while the query matches it or its model", () => {
  assert.equal(names("def")[0], "default");
  assert.equal(names("opus")[0], "default");
  assert.ok(!names("haiku").includes("default"));
});

test("a name not offered can be used as typed, a listed one is not doubled", () => {
  assert.deepEqual(names("gpt-7").at(-1), "use:gpt-7");
  assert.ok(!names("haiku").includes("use:haiku"));
  assert.ok(!names("  ").some((n) => n.startsWith("use:")));
});

test("only a model name can be used, never a flag", () => {
  assert.ok(!names("--dangerously-skip-permissions").some((n) => n.startsWith("use:")));
  assert.ok(!names("opus x").some((n) => n.startsWith("use:")));
  assert.equal(modelName("opus[1m]"), true);
  assert.equal(modelName("-p"), false);
  assert.equal(modelName("$(id)"), false);
});

test("searches provider names and descriptions but returns the exact launch ID", () => {
  const details = { label: "Project helper", provider: "Local proxy", description: "Tools and image input", context: 1048576, output: 32768 };
  const models = [{name:"goophy/coder", recent:true, details}, {name:"other/coder",recent:false}];
  for(const q of ["helper","Local proxy","image input"]) {
    const [row] = modelRows(q,models,"other/coder",fuzzy,true);
    assert.deepEqual(row,{kind:"model",...models[0]});
  }
  assert.deepEqual(modelRows("unlisted",models,"",fuzzy,true),[]);
  assert.deepEqual(modelRows("x/unlisted",models,"",fuzzy,true),[{kind:"custom",name:"x/unlisted"}]);
  assert.deepEqual(modelRows("x/",models,"",fuzzy,true),[]);
});
