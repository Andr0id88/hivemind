import { test } from "node:test";
import assert from "node:assert/strict";
import { blendableBackground, foregroundRGB, patchDomNeutralBackgrounds } from "../src/lib/neutralbg.ts";

test("only dark neutral panels with readable foregrounds blend", () => {
  for (const bg of [0x242628, 0x16181a, 0x303030, 0x000000]) assert.equal(blendableBackground(bg, 0xe4edf3), true);
  for (const bg of [0x203020, 0x301818, 0x183040, 0xc0c0c0, 0xffffff]) assert.equal(blendableBackground(bg, 0xe4edf3), false);
  assert.equal(blendableBackground(0x242628, 0x111111), false, "preserve panels behind dark text");
});

test("foreground guards resolve RGB, indexed, and default colours", () => {
  const colours = { foreground: { rgba: 0xe4edf3ff }, ansi: [{ rgba: 0x121314ff }, { rgba: 0xabcdefFF }] };
  assert.equal(foregroundRGB(0, colours), 0xe4edf3);
  assert.equal(foregroundRGB(0x3000000 | 0x445566, colours), 0x445566);
  assert.equal(foregroundRGB(0x1000001, colours), 0xabcdef);
  assert.equal(foregroundRGB(0x2000000, colours), 0x121314);
  assert.equal(patchDomNeutralBackgrounds({} as never), false);
});
