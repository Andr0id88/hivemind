import {test} from 'node:test';
import assert from 'node:assert/strict';
import {favDigit, starKey, projectRows} from '../src/lib/projectfavs.ts';

const k = (key: string, extra: any = {}) => ({key, code: '', ctrlKey: false, altKey: false, metaKey: false, shiftKey: false, isComposing: false, ...extra});
test('Alt 1-9 is favourite 0-8; anything else is not', () => {
 assert.equal(favDigit(k('1', {altKey: true})), 0);
 assert.equal(favDigit(k('9', {altKey: true})), 8);
 assert.equal(favDigit(k('¡', {altKey: true, code: 'Digit1'})), 0); // a layout that prints another character
 assert.equal(favDigit(k('0', {altKey: true})), null);
 assert.equal(favDigit(k('1')), null);
 assert.equal(favDigit(k('1', {altKey: true, ctrlKey: true})), null);
 assert.equal(favDigit(k('1', {altKey: true, isComposing: true})), null);
});
test('Ctrl S stars', () => {
 assert.ok(starKey(k('s', {ctrlKey: true})));
 assert.ok(starKey(k('S', {ctrlKey: true})));
 assert.ok(!starKey(k('s')));
 assert.ok(!starKey(k('s', {ctrlKey: true, shiftKey: true})));
});
test('favourites first in starred order, then the rest; a query filters both', () => {
 const favs = ['/r/nova-center', '/r/hivemind'], dirs = ['/r/novabot', '/r/hivemind', '/r/nova-center-v2'];
 const score = (q: string, t: string) => (t.includes(q) ? 1 - t.length * 0.01 : null);
 assert.deepEqual(projectRows(favs, dirs, '', score), ['/r/nova-center', '/r/hivemind', '/r/novabot', '/r/nova-center-v2']);
 assert.deepEqual(projectRows(favs, dirs, 'nova', score), ['/r/nova-center', '/r/novabot', '/r/nova-center-v2']);
});
