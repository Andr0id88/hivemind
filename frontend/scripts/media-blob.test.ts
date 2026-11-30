import {test} from 'node:test';
import assert from 'node:assert/strict';
import {blobUrl} from '../src/lib/media-blob.ts';

test('media is handed to the player as one cached blob: URL', async () => {
  let fetched = 0;
  const fetcher = async (url: string) => { fetched++; assert.equal(url, '/a.webm'); return new Response(new Blob(['x'], {type: 'video/webm'})); };
  const first = await blobUrl('/a.webm', fetcher);
  const second = await blobUrl('/a.webm', fetcher);
  assert.match(first, /^blob:/);
  assert.equal(second, first);
  assert.equal(fetched, 1, 'the file is read once');
});

test('a failed read is an error, not an empty source', async () => {
  const fetcher = async () => new Response('', {status: 404});
  await assert.rejects(blobUrl('/missing.webm', fetcher), /404/);
  let ok = 0;
  await blobUrl('/missing.webm', async () => { ok++; return new Response(new Blob(['y'])); });
  assert.equal(ok, 1, 'a failure is not cached');
});
