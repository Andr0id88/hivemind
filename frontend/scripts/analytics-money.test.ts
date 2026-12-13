import { test } from 'node:test';
import assert from 'node:assert/strict';
import { money } from '../src/lib/money.ts';

test('money shows nothing for a group of token-only agents', () => {
  assert.equal(money({ cost: 0, unpriced: 0, noCost: true }), '');
});

test('money keeps its other behaviours', () => {
  assert.equal(money({ cost: 7.9, unpriced: 0 }), '$7.90');
  assert.equal(money({ cost: 0, unpriced: 5 }), '—');
  assert.equal(money({ cost: 1.5, unpriced: 5, noCost: false }), '$1.50 + unpriced');
  assert.equal(money({ cost: 1234.4, unpriced: 0 }), '$1,234');
});
