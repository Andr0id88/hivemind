import test from 'node:test';
import assert from 'node:assert/strict';
import { windowName, validWindowName } from '../src/lib/window-name.ts';

test('window suggestions use project, agent and available task context', () => {
  assert.equal(windowName('/work/project/', 'codex'), 'project · codex');
  assert.equal(windowName('/work/project', 'claude', 'Fix login'), 'Fix login · project · claude');
  assert.equal(windowName('', 'shell'), 'Home · shell');
});
test('window names preserve readable Unicode and reject blank, long or control text', () => {
  assert.equal(validWindowName('  prosjekt · æøå  '), true);
  for (const name of ['', '  ', 'bad\nname', 'bad\x1b', 'x'.repeat(81)]) assert.equal(validWindowName(name), false);
});
