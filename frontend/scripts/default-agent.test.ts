import {test} from 'node:test';
import assert from 'node:assert/strict';
import {resolveDefaultAgent} from '../src/lib/default-agent.ts';

test('an explicit default agent always wins, installed or not', () => {
  assert.equal(resolveDefaultAgent('codex', ['claude', 'codex']), 'codex');
  assert.equal(resolveDefaultAgent('gemini', ['claude']), 'gemini');
  assert.equal(resolveDefaultAgent('copilot', null), 'copilot');
});

test('empty means the first installed agent: Claude Code, Codex, Copilot, then Gemini', () => {
  assert.equal(resolveDefaultAgent('', ['gemini', 'codex']), 'codex');
  assert.equal(resolveDefaultAgent('', ['gemini', 'copilot']), 'copilot');
  assert.equal(resolveDefaultAgent('', ['gemini']), 'gemini');
  assert.equal(resolveDefaultAgent('', ['codex', 'claude']), 'claude');
});

test('empty with nothing known or nothing installed falls back to Claude Code', () => {
  assert.equal(resolveDefaultAgent('', null), 'claude');
  assert.equal(resolveDefaultAgent('', []), 'claude');
  assert.equal(resolveDefaultAgent('', ['unknown-agent']), 'claude');
});

test('manual agents require an explicit preference even when installed alone', () => {
  assert.equal(resolveDefaultAgent('', ['opencode']), 'claude');
  assert.equal(resolveDefaultAgent('opencode', ['claude']), 'opencode');
});
