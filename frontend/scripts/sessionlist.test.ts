import {test} from 'node:test';
import assert from 'node:assert/strict';
import {visibleSessions, indexOfKey} from '../src/lib/sessionlist.ts';

const r = (id: string, extra: any = {}) => ({agent: 'claude', id, fav: false, short: false, ...extra});
test('short sessions are collapsed until asked for, and counted', () => {
 const rows = [r('fav', {fav: true}), r('work'), r('brief', {short: true}), r('guardian', {short: true})];
 assert.deepEqual(visibleSessions(rows, '', false), {rows: [rows[0], rows[1]], hidden: 2});
 assert.deepEqual(visibleSessions(rows, '', true).rows.map(x => x.id), ['fav', 'work', 'brief', 'guardian']);
});
test('a typed query shows every match, short ones last', () => {
 const rows = [r('brief', {short: true}), r('work')];
 assert.deepEqual(visibleSessions(rows, 'x', false), {rows: [rows[1], rows[0]], hidden: 0});
});
test('keeps the selection by key after a reload', () => {
 assert.equal(indexOfKey([r('a'), r('b')], 'claude/b'), 1);
 assert.equal(indexOfKey([r('a')], 'claude/gone'), 0);
});
