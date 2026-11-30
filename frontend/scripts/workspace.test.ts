import {test} from 'node:test';
import assert from 'node:assert/strict';
import {workspaceRows} from '../src/lib/workspace.ts';

test('Workspace deduplicates linked work and distinguishes completion from evidence',()=>{
 const task=(id:string,live:string,state='open',repo='/work/app')=>({id,live,state,repo,worktree:`/trees/${id}`,created:'2026-11-03',title:id}) as any;
 const tasks=[task('idle','idle'),task('active','working'),task('merged','stopped','merged'),task('permission','permission'),task('sibling','working','open','/work/app-other')];
 const items=[{id:'linked',taskId:'idle',repo:'/work/app',state:'ready',updated:'2026-11-03'},{id:'queued',repo:'/work/app',state:'queued',updated:'2026-11-03'},{id:'failed',repo:'/work/app',state:'failed',updated:'2026-11-03'}] as any;
 const rows=workspaceRows(tasks,items,'/work/app');
 assert.equal(rows.length,6);assert.equal(rows.filter(r=>r.task?.id==='idle').length,1);
 assert.equal(rows.find(r=>r.task?.id==='idle')?.state,'Review available');
 assert.equal(rows.find(r=>r.task?.id==='merged')?.state,'Integrated locally');
 assert.equal(rows.find(r=>r.task?.id==='active')?.state,'Working');
 assert.equal(rows.filter(r=>r.attention).length,2);assert.equal(rows.filter(r=>r.working).length,1);assert.equal(rows.filter(r=>r.queued).length,1);
 assert.equal(workspaceRows(tasks,items,'/trees/active').length,1);
 assert.equal(rows.some(r=>/passed|published|released|ready to merge/i.test(r.state)),false);
});

test('only current structured check evidence marks checked work',()=>{
 const task={id:'checked',repo:'/work/app',worktree:'/work/task',state:'open',live:'stopped',created:'2026-11-03',checkReady:true} as any;
 assert.equal(workspaceRows([task],[])[0].state,'Checks passed');
 task.checkReady=false;assert.equal(workspaceRows([task],[])[0].state,'Agent stopped');
});

test('archived records retain identity without invented completion and expose unexpected sessions',()=>{
 const task={id:'old',repo:'/work/app',worktree:'/work/old',state:'archived',live:'stopped',created:'2026-11-03',checkReady:true} as any;
 let row=workspaceRows([task],[])[0];assert.equal(row.state,'Archived');assert.equal(row.inspect,false);assert.equal(row.working,false);assert.equal(row.attention,false);assert.equal(row.task?.id,'old');
 task.live='working';row=workspaceRows([task],[])[0];assert.equal(row.state,'Archived · session detected');assert.equal(row.attention,true);assert.equal(row.working,true);assert.equal(row.inspect,false);
});
