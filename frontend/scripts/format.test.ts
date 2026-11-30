import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parent } from '../src/lib/format.ts';

test('parent is the directory a project lives in', () => {
  assert.equal(parent('/work/projects/hivemind'), '/work/projects');
  assert.equal(parent('/work/projects/hivemind/'), '/work/projects');
  assert.equal(parent('/hivemind'), '/');
  assert.equal(parent('/'), '/');
  assert.equal(parent(''), '');
});
