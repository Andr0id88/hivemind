// A terminal's font size: the setting plus its own Ctrl + / Ctrl − zoom.
import { test } from "node:test";
import assert from "node:assert/strict";
import { termSize } from "../src/lib/termzoom.ts";

test("zoom moves 1px at a time within 6–32", () => {
  assert.equal(termSize(12, 0), 12);
  assert.equal(termSize(12, 2), 14);
  assert.equal(termSize(12, 40), 32);
  assert.equal(termSize(12, -40), 6);
});

test("a font size set above 32 (config.toml allows 48) is kept, not cut to 32", () => {
  assert.equal(termSize(36, 0), 36);
  assert.equal(termSize(36, 1), 37);
  assert.equal(termSize(36, -1), 35);
  assert.equal(termSize(48, 5), 48);
});
