import { test } from 'node:test';
import assert from 'node:assert/strict';
import { extractURLs, terminalURLText, webURL } from '../src/lib/urls.ts';

test('URL extraction deduplicates links, keeps paths and queries, removes prose punctuation', () => {
  const text='See (https://example.org/a_(b)). [docs](https://example.org/docs?q=one&x=two#here) https://example.org/a_(b) http://localhost:3000/app.';
  assert.deepEqual(extractURLs(text).map(r => r.url), ['https://example.org/a_(b)', 'https://example.org/docs?q=one&x=two#here', 'http://localhost:3000/app']);
  for (const raw of ['javascript:alert(1)', 'file:///tmp/file', '--new-window', 'https://']) assert.equal(webURL(raw), null);
});
test('soft-wrapped terminal URLs are rejoined, hard lines and visible/history scopes stay separate', () => {
  const lines=[['older https://old.example',false],['https://example.org/a',false],['/long/path?q=1',true],['next line',false]] as const;
  const buffer={length:lines.length,viewportY:1,getLine:(i:number)=>({isWrapped:lines[i][1],translateToString:()=>lines[i][0]})};
  assert.deepEqual(extractURLs(terminalURLText(buffer,2,false)).map(r=>r.url),['https://example.org/a/long/path?q=1']);
  assert.deepEqual(extractURLs(terminalURLText(buffer,2,true)).map(r=>r.url),['https://old.example/','https://example.org/a/long/path?q=1']);
});
