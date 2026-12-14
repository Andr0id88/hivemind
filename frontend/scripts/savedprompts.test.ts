import {test} from 'node:test';
import assert from 'node:assert/strict';
import {order, startValues, pasteTarget} from '../src/lib/savedprompts.ts';

const p = (id: string, extra: any = {}) => ({id, name: id, target: 'paste', agent: '', text: '', blanks: [], broken: '', stamp: {modTime: 0, size: 0}, last: {}, used: '', fav: false, ...extra});

test('recently used first, then by name, broken last', () => {
 const got = order([p('b'), p('x', {broken: 'typo'}), p('a'), p('c', {used: '2026-10-06T10:00:00Z'})]).map(x => x.id);
 assert.deepEqual(got, ['c', 'a', 'b', 'x']);
});
test('a blank starts with its last value, else its default', () => {
 const v = startValues(p('r', {blanks: [{name: 'area', default: ''}, {name: 'base', default: 'main'}, {name: 'x', default: 'd'}], last: {area: 'auth', x: ''}}));
 assert.deepEqual(v, {area: 'auth', base: 'main', x: 'd'});
});
test('paste needs an agent in focus', () => {
 assert.equal(typeof pasteTarget(null), 'string');
 assert.equal(typeof pasteTarget({agent: '', pane: '', tab: 't1'}), 'string');
 assert.deepEqual(pasteTarget({agent: 'codex', pane: '%3', tab: ''}), {pane: '%3', tab: ''});
 assert.deepEqual(pasteTarget({agent: 'claude', pane: '', tab: 'term-2'}), {pane: '', tab: 'term-2'});
});
test('saving a search hit uses the whole prompt, not the start a hit shows', async () => {
 const {fullPrompt} = await import('../src/lib/savedprompts.ts');
 const hit = {at: '2026-10-06T10:00:00Z', text: 'Review the auth…'};
 assert.equal(fullPrompt(hit, [{at: '2026-10-06T09:00:00Z', text: 'other'}, {at: hit.at, text: 'Review the auth module for races'}]), 'Review the auth module for races');
 assert.equal(fullPrompt(hit, null), 'Review the auth…');
 assert.equal(fullPrompt(hit, []), 'Review the auth…');
});
test('saving one of two prompts with the same timestamp never substitutes the other prompt', async () => {
 const {fullPrompt} = await import('../src/lib/savedprompts.ts');
 const at = '2026-10-06T10:00:00Z';
 const choices = [{at, text:'Update the changelog'}, {at, text:'Review the tests'}];
 assert.equal(fullPrompt({at, text:'Review…'}, choices), 'Review the tests');
 assert.throws(() => fullPrompt({at, text:'Review…'}, [...choices, {at, text:'Review the diff'}]), /same time/);
});
test('paste is refused outside the Terminals view: the agent there is out of sight', () => {
 assert.equal(typeof pasteTarget({agent: 'claude', pane: '', tab: 'term-2'}, 'sessions'), 'string');
 assert.deepEqual(pasteTarget({agent: 'claude', pane: '', tab: 'term-2'}, 'terminals'), {pane: '', tab: 'term-2'});
});
test('the form starts on the first blank, or on the launch button when there are none', async () => {
 const {formFocus} = await import('../src/lib/savedprompts.ts');
 assert.equal(formFocus(2), '.form input');
 assert.equal(formFocus(0), 'button.go');
});
test('after an edit the same prompt stays chosen, keeping values typed for blanks it still has', async () => {
 const {afterEdit} = await import('../src/lib/savedprompts.ts');
 const edited = p('r', {text: 'Review {{area}} for {{risk=races}}', blanks: [{name: 'area', default: ''}, {name: 'risk', default: 'races'}]});
 const got = afterEdit([p('a'), edited], 'r', {area: 'auth', gone: 'x'});
 assert.equal(got.prompt?.text, edited.text);
 assert.deepEqual(got.values, {area: 'auth', risk: 'races'});
 assert.equal(got.index, 1);
 assert.equal(afterEdit([p('a')], 'r', {}).prompt, null); // deleted or renamed away
});
test('favourites first, then recently used, then by name; broken last', () => {
 const got = order([p('b'), p('a', {used: '2026-10-06T10:00:00Z'}), p('z', {fav: true}), p('x', {broken: 'typo', fav: true})]).map(x => x.id);
 assert.deepEqual(got, ['z', 'a', 'b', 'x']);
});
