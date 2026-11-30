// Unit tests for which backdrop the terminal shows.
import { test } from "node:test";
import assert from "node:assert/strict";
import { backdropOf } from "../src/lib/backdrop.ts";

test("each background choice shows its backdrop", () => {
  assert.equal(backdropOf("live", ""), "live");
  assert.equal(backdropOf("picture", ""), "picture");
  assert.equal(backdropOf("image", "data:image/png;base64,AA"), "image");
  assert.equal(backdropOf("none", "data:image/png;base64,AA"), "none");
});

test("your image with none chosen shows a plain background", () => {
  assert.equal(backdropOf("image", ""), "none");
});

test("an unknown choice (a newer config.toml) falls back to the live hive", () => {
  assert.equal(backdropOf("network", ""), "live");
});
