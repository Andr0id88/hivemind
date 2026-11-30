import { test } from "node:test";
import assert from "node:assert/strict";
import { metalExposure } from "../src/lib/hive/material.ts";

test("black metal suppresses grey midtones but retains specular highlights", () => {
  const shade = (n: number) => n * metalExposure(n, 2.25);
  assert.ok(shade(100) < 40);
  assert.ok(shade(230) > 200);
  assert.equal(shade(0), 0);
  assert.equal(shade(255), 255);
  for (let n = 1; n <= 255; n++) assert.ok(shade(n) >= shade(n - 1));
});
