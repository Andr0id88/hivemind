import {test} from 'node:test';
import assert from 'node:assert/strict';
import {parseColor, typeColor, type GraphStyle} from '../src/lib/graph/style.ts';

test('theme colours parse from hex and rgb()', () => {
 assert.deepEqual(parseColor('#78c9e6'), [120, 201, 230]);
 assert.deepEqual(parseColor(' #fff '), [255, 255, 255]);
 assert.deepEqual(parseColor('rgb(1, 2, 3)'), [1, 2, 3]);
 assert.deepEqual(parseColor('rgba(1,2,3,.5)'), [1, 2, 3]);
 assert.deepEqual(parseColor('nonsense', [9, 9, 9]), [9, 9, 9]);
});
test('note types take the theme colours; unknown types are faint', () => {
 const s = {colors: {project: [1, 1, 1], feedback: [2, 2, 2], reference: [3, 3, 3], user: [4, 4, 4], faint: [5, 5, 5]}} as unknown as GraphStyle;
 assert.deepEqual(typeColor(s, 'feedback'), [2, 2, 2]);
 assert.deepEqual(typeColor(s, ''), [5, 5, 5]);
 assert.deepEqual(typeColor(s, 'mystery'), [5, 5, 5]);
});
