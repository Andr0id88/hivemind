import test from 'node:test';
import assert from 'node:assert/strict';
import { fileReferences } from '../src/lib/file-references.ts';
test('finds explicit local file lines, supports markdown spaces and excludes URLs', () => {
  assert.deepEqual(fileReferences('See `internal/a.go:12`, /work/b.ts:3 and [note](/work/a file.md:8). https://host.test:443 ignored. internal/a.go:12 repeated.'),[
    {path:'/work/a file.md',line:8},{path:'internal/a.go',line:12},{path:'/work/b.ts',line:3}
  ]);
});
test('recognizes extensionless paths, common root files, and Unicode file names', () => {
 assert.deepEqual(fileReferences('Dockerfile:8 src/module:12 src/æøå.go:4 Makefile:2'),[
  {path:'Dockerfile',line:8},{path:'src/module',line:12},{path:'src/æøå.go',line:4},{path:'Makefile',line:2}
 ]);
});
