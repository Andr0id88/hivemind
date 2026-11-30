// A submit that is still on its way swallows the next press: Enter twice
// on the Board queued the same work twice.
import { test } from "node:test";
import assert from "node:assert/strict";
import { single } from "../src/lib/single.ts";

const deferred = () => {
  let resolve!: () => void, reject!: (e: Error) => void;
  const p = new Promise<void>((res, rej) => { resolve = res; reject = rej; });
  return { p, resolve, reject };
};

test("a second call while the first is pending does nothing", async () => {
  const d = deferred();
  let calls = 0;
  const run = single(() => { calls++; return d.p; });
  const first = run();
  const second = run();
  d.resolve();
  assert.equal(await first, true);
  assert.equal(await second, false);
  assert.equal(calls, 1);
});

test("once it is done, the next call runs", async () => {
  let calls = 0;
  const run = single(async () => { calls++; });
  await run();
  await run();
  assert.equal(calls, 2);
});

test("a failed call frees it too, and the error reaches the caller", async () => {
  const d = deferred();
  let calls = 0;
  const run = single(() => (++calls === 1 ? d.p : Promise.resolve()));
  const first = run();
  d.reject(new Error("no"));
  await assert.rejects(first, /no/);
  await run();
  assert.equal(calls, 2);
});

test("busy says when it starts and ends", async () => {
  const d = deferred();
  const seen: boolean[] = [];
  const run = single(() => d.p, (b) => seen.push(b));
  const first = run();
  assert.deepEqual(seen, [true]);
  d.resolve();
  await first;
  assert.deepEqual(seen, [true, false]);
});
