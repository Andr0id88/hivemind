import {test} from 'node:test';
import assert from 'node:assert/strict';
import {pointerIntent} from '../src/lib/pointerintent.ts';

const at = (x: number, y: number) => ({clientX: x, clientY: y});

test('a list opening under a resting pointer selects nothing', () => {
 const h = pointerIntent();
 let picked = -1;
 h.over(at(400, 300), () => (picked = 1)); // the row appears under the pointer
 h.over(at(400, 300), () => (picked = 1)); // layout settles: same spot again
 assert.equal(picked, -1);
});
test('once the pointer moves, the row under it is selected', () => {
 const h = pointerIntent();
 let picked = -1;
 h.over(at(400, 300), () => (picked = 1));
 h.over(at(402, 305), () => (picked = 2));
 assert.equal(picked, 2);
 h.over(at(402, 340), () => (picked = 3));
 assert.equal(picked, 3);
});
test('reopening forgets the earlier movement', () => {
 const h = pointerIntent();
 let picked = -1;
 h.over(at(1, 1), () => {}); h.over(at(9, 9), () => {});
 h.reset();
 h.over(at(9, 9), () => (picked = 1));
 assert.equal(picked, -1);
});
test('after moving, a list redrawn under the still pointer does not select', () => {
 const h = pointerIntent();
 let picked = -1;
 h.over(at(400, 300), () => {});
 h.over(at(402, 305), () => (picked = 2));
 h.over(at(402, 305), () => (picked = 9)); // the rows changed under a pointer that did not move
 assert.equal(picked, 2);
});
