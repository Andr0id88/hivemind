// The next or previous of a row of tabs, round the ends.
import { test } from "node:test";
import assert from "node:assert/strict";
import { cycle } from "../src/lib/cycle.ts";

test("next and previous wrap round, and an unknown current starts at the ends", () => {
  const ids = ["prompts", "timeline", "files"];
  assert.equal(cycle(ids, "prompts", 1), "timeline");
  assert.equal(cycle(ids, "files", 1), "prompts");
  assert.equal(cycle(ids, "prompts", -1), "files");
  assert.equal(cycle(ids, "gone", 1), "prompts");
  assert.equal(cycle(ids, "gone", -1), "files");
  assert.equal(cycle([], "x", 1), undefined);
});
