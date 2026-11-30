import {test} from 'node:test';
import assert from 'node:assert/strict';
import {initialPlacement, tildePath, fullPath} from '../src/lib/new-terminal.ts';

test('the dialog always opens on New window', () => {
  assert.equal(initialPlacement, 'window', 'the dialog always opens on New window');
});

test('home paths are shown with a tilde and sent in full', () => {
  assert.equal(tildePath('/home/fixture/repo/atlas', '/home/fixture'), '~/repo/atlas');
  assert.equal(tildePath('/home/fixture', '/home/fixture/'), '~');
  assert.equal(tildePath('/home/fixture2/atlas', '/home/fixture'), '/home/fixture2/atlas', 'a sibling home is not this home');
  assert.equal(tildePath('/srv/atlas', '/home/fixture'), '/srv/atlas');
  assert.equal(tildePath('/home/fixture/atlas', ''), '/home/fixture/atlas', 'unknown home leaves the path alone');
  assert.equal(fullPath('~/repo/atlas', '/home/fixture'), '/home/fixture/repo/atlas');
  assert.equal(fullPath('~', '/home/fixture'), '/home/fixture');
  assert.equal(fullPath('~/atlas', ''), '~/atlas');
  assert.equal(fullPath('/srv/~/x', '/home/fixture'), '/srv/~/x');
});
