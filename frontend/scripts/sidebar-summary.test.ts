import { test } from 'node:test';
import assert from 'node:assert/strict';
import { sidebarQuota, sidebarActivity, sidebarActivityLabel } from '../src/lib/sidebar-summary.ts';
import type { Agent, Window } from '../src/lib/api/overview.ts';

const now = Date.parse('2026-11-02T12:00:00Z');
const window = (overrides: Partial<Window> = {}): Window => ({ name:'5h', label:'5h', state:'live', usedPct:42, observedAt:'2026-11-02T11:55:00Z', resetsAt:'2026-11-02T14:10:00Z', pace:0, unlimited:false, used:0, limit:0, forecast:{enough:false, perHour:0}, ...overrides });
const agent = (windows: Window[] | null, overrides: Partial<Agent> = {}): Agent => ({ id:'claude',name:'Claude',found:true,probed:true,binary:'',version:'',plan:'',quotaFrom:'',windows,today:{tokens:0,cacheReadPct:0,sessions:0},skipped:0,...overrides });

test('usage carries its period and reset; activity does not affect account quota', () => {
  assert.deepEqual(sidebarQuota(agent([window()]),now), {text:'5h · 42% used', period:'5h', value:'42% used', short:'42%', note:'Resets in 2h 10m',percent:42,stale:false,unlimited:false});
  assert.equal(sidebarQuota(agent([window({label:'premium',usedPct:71,limit:300,used:213})]),now).text,'premium · 71% used');
});
test('the row value is the bare percent, or the state word when there is no number', () => {
  assert.equal(sidebarQuota(agent([window()]),now).short,'42%');
  assert.equal(sidebarQuota(agent([window({state:'stale'})]),now).short,'42%');
  assert.equal(sidebarQuota(agent([window({state:'reset'})]),now).short,'Reset');
  assert.equal(sidebarQuota(agent([window({unlimited:true})]),now).short,'∞');
  assert.equal(sidebarQuota(agent([window({state:'unknown'})]),now).short,'Unknown');
  assert.equal(sidebarQuota(agent(null,{error:'read failed'}),now).short,'Unavailable');
  assert.equal(sidebarQuota(agent(null),now,false).short,'Reading…');
});
test('unlimited wins over a passed reset date: no number can have gone stale', () => {
  // Copilot: every window unlimited, last seen in September, reset date 1 October.
  const q=sidebarQuota(agent([window({name:'premium',label:'premium',unlimited:true,observedAt:'2026-09-26T19:43:45Z',resetsAt:'2026-10-01T00:00:00Z',state:'reset'})],{id:'copilot'}),now);
  assert.equal(q.short,'∞'); assert.equal(q.unlimited,true); assert.equal(q.percent,null);
  assert.match(q.text,/premium · unlimited/); assert.doesNotMatch(q.value,/Reset/);
  assert.equal(sidebarQuota(agent([window({unlimited:true})]),now).unlimited,true);
  assert.equal(sidebarQuota(agent([window({state:'reset'})]),now).unlimited,false);
});
test('mixed provider cards expose a common period/value row without inventing equivalent limits', () => {
  const claude=sidebarQuota(agent([window({state:'reset'})]),now);
  const codex=sidebarQuota(agent([window({name:'7d',label:'7d',usedPct:48,resetsAt:'2026-11-08T20:00:00Z'})],{id:'codex'}),now);
  const copilot=sidebarQuota(agent([window({name:'premium',label:'premium',state:'reset'})],{id:'copilot'}),now);
  assert.deepEqual([claude,codex,copilot].map(q=>[q.period,q.value,q.note,q.percent]),[
    ['5h','Reset','Awaiting reading',null],['7d','48% used','Resets in 6d 8h',48],['Premium','Reset','Awaiting reading',null],
  ]);
  assert.equal(sidebarQuota(agent(null),now).period,'Usage');
  assert.equal(sidebarQuota(agent(null),now).value,'Unknown');
  assert.equal(sidebarQuota(agent(null,{error:'read failed'}),now).value,'Unavailable');
  assert.equal(sidebarQuota(agent([window({unlimited:true})]),now).value,'Unlimited');
});
test('unknown, unavailable, loading and not installed remain distinct', () => {
  assert.equal(sidebarQuota(agent(null),now).text,'Usage unknown');
  assert.equal(sidebarQuota(agent(null),now,false).text,'Reading usage…');
  assert.equal(sidebarQuota(agent(null,{error:'read failed'}),now).text,'Usage unavailable');
  assert.equal(sidebarQuota(agent(null,{probed:false}),now).text,'Checking usage…');
  assert.equal(sidebarQuota(agent(null,{found:false}),now).text,'Not installed');
  for (const w of [window({state:'unknown'}),window({usedPct:NaN}),window({usedPct:-1})]) assert.equal(sidebarQuota(agent([w]),now).percent,null);
});
test('reset is not zero, even before backend state catches up; primary window stays stable', () => {
  for (const w of [window({state:'reset'}),window({resetsAt:'2026-11-02T11:00:00Z'})]) {
    const q=sidebarQuota(agent([w,window({name:'7d',label:'7d'})]),now);
    assert.equal(q.text,'5h window reset'); assert.equal(q.percent,null);
  }
});
test('stale usage and unlimited entitlement never claim a fresh equivalent quota', () => {
  const q=sidebarQuota(agent([window({state:'stale'})]),now);
  assert.match(q.text,/last seen/); assert.equal(q.note,'Last seen 5m ago'); assert.equal(q.stale,true);
  assert.equal(sidebarQuota(agent([window({unlimited:true,label:'chat'})]),now).percent,null);
  const mixed=sidebarQuota(agent([window({unlimited:true,label:'chat'}),window({label:'premium',usedPct:71})]),now);
  assert.equal(mixed.text,'premium · 71% used');
});
test('activity distinguishes exact approval, possible approval and completed turns', () => {
  assert.equal(sidebarActivity([{state:'permission',exact:false}]),'May need approval');
  assert.equal(sidebarActivity([{state:'permission',exact:true},{state:'working',exact:true}]),'Needs approval');
  assert.equal(sidebarActivity([{state:'idle',exact:true}]),'Turn completed');
  assert.equal(sidebarActivity([]),'No live session');
  assert.equal(sidebarActivityLabel(sidebarActivity([])), '', 'quiet activity is omitted from the visual heading');
  assert.equal(sidebarActivityLabel(sidebarActivity([{state:'idle',exact:true}])), 'Turn done', 'completed turn does not imply completed task');
  assert.equal(sidebarActivityLabel(sidebarActivity([{state:'permission',exact:false}])), 'Approval possible', 'inferred approval stays uncertain');
  assert.equal(sidebarActivityLabel(sidebarActivity([{state:'failed',exact:true}])), 'Failed');
});
test('stale daemon activity is not current work and does not hide direct observations', () => {
  const stale={state:'pending',exact:false,stale:true};
  assert.equal(sidebarActivity([stale]),'Last known session state');
  assert.equal(sidebarActivity([],true),'Discovery unavailable');
  assert.equal(sidebarActivity([stale,{state:'working',exact:true}],true),'Working · discovery incomplete');
  assert.equal(sidebarActivity([{state:'working',exact:true}]),'Working','independent Claude activity stays current');
  assert.equal(sidebarActivity([{state:'permission',exact:true,stale:true}],true),'Last known session state','stale requests never imply current approval');
});
test('an agent that reports no limits shows its turns today and says why, with no bar', () => {
  const gemini = (overrides: Partial<Agent> = {}) => agent(null,{id:'gemini',name:'Gemini',quotaFrom:'not available',quotaReason:'Gemini does not report limits locally',today:{tokens:1200,cacheReadPct:0,sessions:1,turns:3},...overrides});
  assert.deepEqual(sidebarQuota(gemini(),now), {text:'Gemini does not report limits locally', period:'Today', value:'3 turns', short:'3×', note:'3 turns today', percent:null, stale:false, unlimited:false});
  assert.equal(sidebarQuota(gemini({today:{tokens:0,cacheReadPct:0,sessions:0,turns:1}}),now).value,'1 turn');
  assert.equal(sidebarQuota(gemini({today:{tokens:0,cacheReadPct:0,sessions:0,turns:0}}),now).short,'0×');
  // A compact unit, so the row does not read "Gemini 3" like a model name; capped to fit at 180 px.
  const many = (turns: number) => sidebarQuota(gemini({today:{tokens:0,cacheReadPct:0,sessions:0,turns}}),now);
  assert.equal(many(99).short,'99×');
  assert.equal(many(100).short,'99+');
  assert.equal(many(128).short,'99+');
  assert.equal(many(128).note,'128 turns today','the full count stays in the title and accessible name');
  // Before the first scan the count is not known yet; install and read states still win.
  assert.equal(sidebarQuota(gemini(),now,false).short,'Reading…');
  assert.equal(sidebarQuota(gemini({found:false}),now).short,'Not installed');
  assert.equal(sidebarQuota(gemini({error:'read failed'}),now).short,'Unavailable');
});
