import { test } from "node:test";
import assert from "node:assert/strict";
import { headingLayout } from "../src/lib/heading.ts";

test("narrow letters have the same visible gaps as wide letters", () => {
  const { glyphs, width } = headingLayout("SETTINGS")!;
  for (let i = 1; i < glyphs.length; i++) assert.equal(glyphs[i].left - glyphs[i - 1].right, 6);
  assert.equal(width, glyphs.at(-1)!.right);
  assert.ok(headingLayout("III")!.width < headingLayout("MMM")!.width / 3);
});

test("word boundaries and angled pairs have intentional spacing", () => {
  const spaced = headingLayout("CONFIG SYNC")!.glyphs;
  assert.equal(spaced[6].left - spaced[5].right, 16);
  const angled = headingLayout("AV")!.glyphs;
  assert.equal(angled[1].left - angled[0].right, 4);
  assert.equal(headingLayout("Version 2"), null, "unknown characters use normal text rather than disappear");
});
