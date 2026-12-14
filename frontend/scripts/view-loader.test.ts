import assert from "node:assert/strict";
import test from "node:test";
import { viewLoader } from "../src/lib/view-loader.ts";

test("concurrent visits share one import and later visits open synchronously", async () => {
  const view = { default: () => {} };
  let requests = 0;
  const open = viewLoader("Sessions", async () => {
    requests++;
    return view;
  });

  const first = open();
  assert.ok(first instanceof Promise);
  assert.equal(open(), first);
  assert.equal(await first, view);
  for (let i = 0; i < 100; i++) assert.equal(open(), view);
  assert.equal(requests, 1);
});
