import { test } from 'node:test';
import assert from 'node:assert/strict';
import { Feed, type Entry } from '../src/lib/termfeed.ts';

function deferred<T>() {
  let resolve!: (v: T) => void, reject!: (e: unknown) => void;
  const promise = new Promise<T>((a, b) => {
    resolve = a;
    reject = b;
  });
  return { promise, resolve, reject };
}
const e = (seq: number, data = '', done = false): Entry => ({ seq, data, done, error: '' });
const tick = () => new Promise((r) => setTimeout(r, 0));

test('fetches from where it is, in order, without repeating an entry', async () => {
  const asked: number[] = [],
    got: string[] = [];
  const replies = [
    [e(1, 'a'), e(3, 'b')],
    [e(3, 'b'), e(5, 'c', true)],
  ];
  const f = new Feed(
    async (_id, after) => {
      asked.push(after);
      return { entries: replies.shift() ?? [], missed: false };
    },
    (_id, x) => got.push(x.data + (x.done ? '.' : '')),
    () => {},
  );
  f.ready('t');
  await f.idle('t');
  f.want('t');
  await f.idle('t');
  assert.deepEqual(asked, [0, 3]);
  assert.deepEqual(got, ['a', 'b', 'c.']);
});
test('notices during a fetch become one more fetch, never two at once', async () => {
  let inflight = 0,
    most = 0,
    calls = 0;
  const gates = [deferred<any>(), deferred<any>()];
  const f = new Feed(
    async () => {
      inflight++;
      most = Math.max(most, inflight);
      const g = gates[calls++];
      const r = await g.promise;
      inflight--;
      return r;
    },
    () => {},
    () => {},
  );
  f.ready('t');
  f.want('t');
  f.want('t');
  await tick();
  gates[0].resolve({ entries: [e(1, 'a')], missed: false });
  await tick();
  await tick();
  gates[1].resolve({ entries: [], missed: false });
  await f.idle('t');
  assert.equal(most, 1);
  assert.equal(calls, 2);
});
test('a terminal that is not ready yet is fetched when it becomes ready', async () => {
  const got: string[] = [];
  const f = new Feed(
    async () => ({ entries: [e(1, 'early')], missed: false }),
    (_id, x) => got.push(x.data),
    () => {},
  );
  f.want('t');
  await tick();
  assert.deepEqual(got, []);
  f.ready('t');
  await f.idle('t');
  assert.deepEqual(got, ['early']);
});
test('a gap is reported before the entries after it', async () => {
  const log: string[] = [];
  const f = new Feed(
    async () => ({ entries: [e(9, 'z')], missed: true }),
    (_id, x) => log.push(x.data),
    () => log.push('gap'),
  );
  f.ready('t');
  await f.idle('t');
  assert.deepEqual(log, ['gap', 'z']);
});
test('a failed fetch is retried; a dropped terminal is not fetched again', async () => {
  let n = 0;
  const got: string[] = [];
  const f = new Feed(
    async () => {
      if (n++ === 0) throw new Error('offline');
      return { entries: [e(1, 'ok')], missed: false };
    },
    (_id, x) => got.push(x.data),
    () => {},
    1,
  );
  f.ready('t');
  await new Promise((r) => setTimeout(r, 20));
  await f.idle('t');
  assert.deepEqual(got, ['ok']);
  f.drop('t');
  f.want('t');
  await tick();
  assert.equal(n, 2);
});

test('a successful foreground retry cancels the failed fetch timer', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  let calls = 0;
  const f = new Feed(
    async () => {
      if (++calls === 1) throw Error('offline');
      return { entries: [], missed: false };
    },
    () => {},
    () => {},
  );
  f.ready('tab');
  await f.idle('tab');
  f.want('tab');
  await f.idle('tab');
  t.mock.timers.tick(1500);
  await f.idle('tab');
  assert.equal(calls, 2);
});

test('a late retry cannot poll a new tab with a reused id', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  let calls = 0;
  const f = new Feed(
    async () => {
      if (++calls === 1) throw Error('offline');
      return { entries: [], missed: false };
    },
    () => {},
    () => {},
  );
  f.ready('tab');
  await f.idle('tab');
  f.drop('tab');
  f.ready('tab');
  await f.idle('tab');
  t.mock.timers.tick(1500);
  await f.idle('tab');
  assert.equal(calls, 2);
});

test('distinguishes restored history from duplicate live output throughout the first batch', async () => {
  const seen: string[] = [];
  const replay = (seq: number) => ({ ...e(seq), replay: true });
  const f = new Feed(
    async (_id, after) => ({ entries: after ? [replay(5)] : [replay(1), replay(2), e(3)], missed: false }),
    (_id, _entry, delivery) => seen.push(delivery),
    () => {},
  );
  f.ready('t');
  await f.idle('t');
  f.want('t');
  await f.idle('t');
  assert.deepEqual(seen, ['history', 'history', 'live', 'duplicate']);
});
