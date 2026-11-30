import { test } from 'node:test';
import assert from 'node:assert/strict';
import { taskStatus, taskStage, canInspect, linkedTasks, issueView } from '../src/lib/issue-workflow.ts';
import { direction, listItems } from '../src/lib/keys/regions.ts';
import type { Task } from '../src/lib/api/tasks.ts';
const task = (extra: Partial<Task> = {}): Task => ({id:'a',state:'open',live:'idle',created:'2026-01-01',issueUrl:'https://github.com/example/repo/issues/1',...extra} as Task);
test('idle, stopped, waiting and integrated work retain distinct meanings', () => {
  assert.equal(taskStatus(task()),'Idle');
  assert.equal(taskStatus(task({live:'stopped'})),'Stopped');
  assert.equal(taskStage(task({live:'permission'})),'input');
  assert.equal(canInspect(task({live:'permission'})),false);
  assert.equal(canInspect(task({live:'stopped'})),true);
  assert.equal(taskStatus(task({state:'merged',live:'working'})),'Integrated locally');
  assert.equal(taskStage(task({state:'discarded'})),'unstarted');
});
test('all linked attempts are retained with active tasks first, deterministically', () => {
  const tasks = [task({id:'old',state:'merged',created:'2026-11-01'}),task({id:'live'}),task({id:'other',issueUrl:'https://github.com/example/repo/issues/2'})];
  assert.deepEqual(linkedTasks(tasks,'https://github.com/Example/Repo/issues/1/').map(t=>t.id),['live','old']);
  assert.equal(tasks[0].id,'old');
});
test('saved views tolerate malformed data and constrain layout widths', () => {
  assert.equal(issueView(null).layout,'list');
  assert.equal(issueView({filter:'invented',width:900,scroll:-1}).filter,'all');
  assert.equal(issueView({width:900}).width,65);
  assert.equal(issueView({width:NaN}).width,48);
  assert.equal(issueView({scroll:-1}).scroll,0);
});
test('region shortcuts preserve modifiers and composition', () => {
  const key = (key: string, extra = {}) => ({key,ctrlKey:false,shiftKey:false,metaKey:false,altKey:false,isComposing:false,...extra});
  assert.equal(direction(key('j')),'next');assert.equal(direction(key('h')),'left');
  assert.equal(direction(key('j',{ctrlKey:true})),'next');
  for (const modifiers of [{isComposing:true},{altKey:true},{metaKey:true},{shiftKey:true}]) assert.equal(direction(key('j',modifiers)),null);
  assert.equal(direction(key('G',{shiftKey:true})),'last');
});

test('row navigation skips batch controls but plain menus retain their controls', () => {
  const element = (name:string, hidden=false, disabled=false) => ({
    name, matches:(selector:string)=>selector===':disabled'&&disabled,
    getClientRects:()=>hidden?[]:[{}],
  }) as unknown as HTMLElement;
  const checkbox=element('batch checkbox'), first=element('first issue'), second=element('second issue');
  const hidden=element('hidden issue',true), disabled=element('disabled issue',false,true);
  const root={querySelectorAll:(selector:string)=>selector==='[data-item]'?[first,hidden,disabled,second]:[checkbox,first,hidden,disabled,second]} as unknown as HTMLElement;
  assert.deepEqual(listItems(root),[first,second]);
  const menu={querySelectorAll:(selector:string)=>selector==='[data-item]'?[]:[first,second]} as unknown as HTMLElement;
  assert.deepEqual(listItems(menu),[first,second]);
  const hiddenRows={querySelectorAll:(selector:string)=>selector==='[data-item]'?[hidden]:[checkbox,hidden]} as unknown as HTMLElement;
  assert.deepEqual(listItems(hiddenRows),[],'a list with no visible rows does not redirect row shortcuts to its selection controls');
});
