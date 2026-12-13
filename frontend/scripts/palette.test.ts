import { test } from 'node:test';
import assert from 'node:assert/strict';
import { paletteRows } from '../src/lib/keys/palette.ts';
import { recentFirst } from '../src/lib/recency.ts';
const command = (id: string) => ({ id, title: id, group: 'App' });
const all = ['terminal.background.focus', 'terminal.switch', 'agents.working', 'agent.menu', 'prompts.saved', 'terminal.new', 'settings.open', 'uncommon.command'].map(command);

test('recent commands lead, unavailable IDs are ignored, suggestions do not duplicate them', () => {
  const rows = paletteRows(all, '', ['missing', 'terminal.switch', 'agents.working', 'terminal.background.focus'], 'terminals');
  assert.deepEqual(rows.slice(0, 2).map(r => [r.command.id, r.section]), [['terminal.switch', 'Recent'], ['agents.working', 'Recent']]);
  assert.equal(rows[2].command.id, 'terminal.background.focus');
  assert.equal(rows[2].section, 'For this terminal');
  assert.equal(new Set(rows.map(r => r.command.id)).size, rows.length);
});
test('first use has no invented history and search reaches commands beyond suggestions', () => {
  assert.ok(paletteRows(all, '', [], 'terminals').every(r => r.section !== 'Recent'));
  assert.equal(paletteRows(all, 'uncommon', [], 'terminals')[0].command.id, 'uncommon.command');
  assert.deepEqual(paletteRows([...all, { ...command('hidden'), palette: false }, { ...command('unavailable'), available: () => false }], 'hidden', [], 'terminals'), []);
  assert.deepEqual(paletteRows([{ ...command('unavailable'), available: () => false }], '', ['unavailable'], 'terminals'), []);
});
test('recency promotes an ID once and bounds stored history', () => {
  assert.deepEqual(recentFirst(['b', 'a', 'c'], 'a', 3), ['a', 'b', 'c']);
  assert.equal(recentFirst(Array.from({length: 40}, (_, i) => String(i)), 'next').length, 24);
});

test('old destination names remain searchable as descriptive aliases', () => {
 const commands=[{id:'go.brain',title:'Memory',description:'Brain: shared memory and maintenance',group:'Go to'},{id:'go.config',title:'Library',description:'Knowledge: instructions, skills and editor',group:'Go to'}];
 assert.equal(paletteRows(commands,'Brain',[],'hive')[0].command.id,'go.brain');
 assert.equal(paletteRows(commands,'Knowledge',[],'hive')[0].command.id,'go.config');
});

test('browsing and searching include every matching command beyond eight rows', () => {
  const many = Array.from({length: 19}, (_, i) => command('activity.' + i));
  for (const query of ['', 'activity']) {
    const rows = paletteRows(many, query, [], 'sessions');
    assert.equal(rows.length, many.length);
    assert.equal(new Set(rows.map(r => r.command.id)).size, many.length);
  }
});

test('setting control beats incidental mentions of its key and settings browse by category', () => {
  const settings = [
    {...command('setting.terminal.font_size'), group:'Settings', settingKey:'terminal.font_size', title:'Font size', description:'Terminals · terminal.font_size'},
    {...command('setting.notify.waiting'), group:'Settings', settingKey:'notify.waiting', title:'An agent waits for me', description:'Notifications · notify.waiting'},
  ];
  const other = {...command('help'), description:'How to edit terminal.font_size'};
  assert.equal(paletteRows([other,...settings], 'terminal.font_size', [], 'sessions')[0].command.id, settings[0].id);
  assert.deepEqual(paletteRows(settings, 'font', [], 'sessions').map(r=>r.command.id), [settings[0].id]);
  assert.equal(paletteRows(settings, '', [], 'sessions', 'Settings')[0].section, 'Common settings');
});
