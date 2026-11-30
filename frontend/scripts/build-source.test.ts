import {test} from 'node:test';
import assert from 'node:assert/strict';
import {sourceToolsVisible} from '../src/lib/build-source.ts';

const src = (saved: string, detected: string) => ({saved, detected, resolved: saved || detected, executable: '/x/hivemind', problem: ''});

test('a release install with no checkout and no saved source hides the source and branch tools', () => {
  assert.equal(sourceToolsVisible(src('', ''), ''), false);
  assert.equal(sourceToolsVisible({...src('', ''), problem: 'No Hivemind source checkout was found.'}, ''), false);
});

test('a detected checkout or a saved source shows them', () => {
  assert.equal(sourceToolsVisible(src('', '/home/u/hivemind'), ''), true);
  assert.equal(sourceToolsVisible(src('/home/u/hm', ''), ''), true);
});

test('until the source is read nothing shows; a failed read shows, with its error', () => {
  assert.equal(sourceToolsVisible(null, ''), false);
  assert.equal(sourceToolsVisible(null, 'DeveloperService unavailable'), true);
});
