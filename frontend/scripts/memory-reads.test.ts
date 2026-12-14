import { test } from 'node:test';
import assert from 'node:assert/strict';
import { latestReads } from '../src/lib/memory-reads.ts';

test('late status failures and late successes cannot overwrite a more recent read', async () => {
  const errors: Record<string, string> = {};
  const load = latestReads(errors, String);
  const slow = Promise.withResolvers<string>();
  const log: string[] = [];
  const save = (entry: string) => {
    log.push(entry);
  };
  const old = load('status', () => slow.promise, save);
  await load('projects', async () => 'repo', save);
  await load('status', async () => 'fresh', save);
  slow.reject('stale failure');
  await old;
  assert.deepEqual(errors, {});
  const late = Promise.withResolvers<string>();
  const oldStatus = load('status', () => late.promise, save);
  await load(
    'status',
    async () => {
      throw 'unavailable';
    },
    save,
  );
  late.resolve('stale success');
  await oldStatus;
  assert.deepEqual(log, ['repo', 'fresh']);
  assert.deepEqual(errors, { status: 'unavailable' });
});
