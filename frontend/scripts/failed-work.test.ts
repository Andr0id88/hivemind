import {test} from 'node:test';
import assert from 'node:assert/strict';
import {failedWork} from '../src/lib/failed-work.ts';
import {needsOrder} from '../src/lib/needs.ts';
import {sidebarActivity} from '../src/lib/sidebar-summary.ts';
const item={id:'a',repo:'/work/demo',agent:'codex',prompt:'Fix the failing test\nextra context',pinned:true,created:'2026-11-02T10:00:00Z',updated:'2026-11-02T11:00:00Z',state:'failed' as const,note:'Review failed',taskId:'task-a'};
test('only recorded failures become attention; idle, cancellation text and pending are not inferred failures',()=>{
 const got=failedWork([item,{...item,id:'b',state:'running',note:'failed appears in output'},{...item,id:'c',state:'done'}]);
 assert.equal(got.length,1);assert.equal(got[0].state,'failed');assert.equal(got[0].exact,true);
 assert.equal(got[0].boardID,'a');assert.equal(got[0].taskID,'task-a');assert.equal(got[0].title,'Fix the failing test');
 assert.match(got[0].why,/Review failed/);assert.equal(got[0].source,'board');
});
test('failed work without a created task still opens its board record and does not claim a live agent',()=>{
 const [got]=failedWork([{...item,taskId:undefined,agent:'',note:'Launch failed'}]);
 assert.equal(got.boardID,'a');assert.equal(got.pid,0);assert.equal(got.agent,'');assert.match(got.why,/Launch failed/);
});
test('permission, recorded failure, then completed turn share attention ordering and distinct labels',()=>{
 const [failure]=failedWork([item]);const idle={...failure,session:'idle',state:'idle'},permission={...failure,session:'permission',state:'permission'};
 assert.deepEqual(needsOrder([idle,failure,permission]).map(i=>i.state),['permission','failed','idle']);
 assert.equal(sidebarActivity([failure]),'Work failed');assert.equal(sidebarActivity([idle]),'Turn completed');
});
