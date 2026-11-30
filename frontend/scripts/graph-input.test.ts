import {test} from 'node:test';
import assert from 'node:assert/strict';
import {graphAction, searchSwallows, flowAwake} from '../src/lib/graph/input.ts';

const k = (key: string, mods: any = {}) => ({key, ctrlKey: false, altKey: false, metaKey: false, ...mods});
test('graph keys map to actions', () => {
 assert.equal(graphAction(k('j'), ''), 'next');
 assert.equal(graphAction(k('ArrowUp'), ''), 'prev');
 assert.equal(graphAction(k('Backspace'), ''), 'back');
 assert.equal(graphAction(k('='), ''), 'zoomIn');
 assert.equal(graphAction(k('x'), ''), null);
});
test('the second key of a g sequence or the leader belongs to the app', () => {
 assert.equal(graphAction(k('o'), 'g'), null);    // g o: Overview, not open
 assert.equal(graphAction(k('s'), 'leader'), null);
 assert.equal(graphAction(k('j', {ctrlKey: true}), ''), null);
 assert.equal(graphAction(k(' '), ''), null);     // Space is the leader
});
test('the search field keeps only Enter and Escape; chords reach the app', () => {
 assert.equal(searchSwallows(k('Enter')), true);
 assert.equal(searchSwallows(k('Escape')), true);
 assert.equal(searchSwallows(k(' ', {ctrlKey: true})), false); // the leader
 assert.equal(searchSwallows(k('k', {ctrlKey: true})), false); // the palette
 assert.equal(searchSwallows(k('a')), false);
});
test('the flowing light sleeps after a while without input, and while hidden', () => {
 assert.equal(flowAwake(1000, 5000, false, false), true);
 assert.equal(flowAwake(1000, 1000 + 20_001, false, false), false);
 assert.equal(flowAwake(1000, 2000, true, false), false);   // the window is hidden
 assert.equal(flowAwake(1000, 2000, false, true), false);   // reduced motion
});
