import assert from 'node:assert/strict';
import { test } from 'node:test';
import { TerminalIO } from '../src/lib/terminal-io.ts';

test('an unacknowledged keystroke prevents queued Enter and is never replayed', async () => {
  const writes: string[] = [];
  const failures: unknown[] = [];
  const input = Promise.withResolvers<void>();
  const io = new TerminalIO(
    async (text) => {
      writes.push(text);
      if (writes.length === 1) await input.promise;
    },
    async () => {},
    (_, e) => failures.push(e),
  );

  const first = io.type('a');
  const enter = io.type('\r');
  const failure = new Error('transport offline');
  input.reject(failure);
  assert.deepEqual(await Promise.all([first, enter]), [false, false]);
  assert.equal(await io.type('blocked'), false);
  assert.deepEqual(failures, [failure]);
  io.resume();
  assert.equal(await io.type('new'), true);
  assert.deepEqual(writes, ['a', 'new']);
});

test('resuming after a failed send cannot release an older paste or its queued Enter', async () => {
  const writes: string[] = [];
  const clipboard = Promise.withResolvers<string>();
  const io = new TerminalIO(
    async (text) => {
      if (text === 'lost') throw Error('offline');
      writes.push(text);
    },
    async () => {},
    () => {},
  );
  const previous = io.type('lost');
  const paste = io.prepare(async (current) => {
    const text = await clipboard.promise;
    if (current()) await io.type(text);
  });
  const enter = io.prepare(() => { void io.type('\r'); });
  assert.equal(await previous, false);
  io.resume();
  await io.prepare(() => { void io.type('new'); });
  clipboard.resolve('old');
  await Promise.all([paste, enter]);
  assert.deepEqual(writes, ['new']);
});

test('sizes are ordered, coalesced and retryable after a failed resize', async () => {
  const sizes: number[] = [];
  const gate = Promise.withResolvers<void>();
  const errors: string[] = [];
  const io = new TerminalIO(
    async () => {},
    async (cols) => {
      sizes.push(cols);
      if (sizes.length === 1) await gate.promise;
      if (sizes.length === 2) throw Error('resize failed');
    },
    (kind) => errors.push(kind),
  );
  const first = io.resize(80, 24);
  io.resize(80, 24);
  io.resize(90, 25);
  io.resize(100, 26);
  assert.deepEqual(sizes, [80]);
  gate.resolve();
  await first;
  await io.resize(100, 26);
  await io.resize(100, 26);
  await io.resize(100, 27);
  assert.deepEqual(errors, ['resize']);
  assert.deepEqual(sizes, [80, 100, 100, 100]);
});

test('disposal discards pending I/O and late errors', async () => {
  const gate = Promise.withResolvers<void>();
  const writes: string[] = [];
  const io = new TerminalIO(
    async (text) => {
      writes.push(text);
      await gate.promise;
    },
    async () => {
      await gate.promise;
    },
    () => assert.fail('late notification'),
  );
  const send = io.type('a'),
    more = io.type('b'),
    size = io.resize(80, 24);
  await Promise.resolve(); // The first write is in flight when the tab closes.
  io.dispose();
  gate.reject(Error('closed'));
  await Promise.all([send, more, size]);
  assert.deepEqual(writes, ['a']);
});
