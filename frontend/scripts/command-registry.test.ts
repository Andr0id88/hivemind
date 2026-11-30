// Compile the actual rune module, as preview-state tests do. The browser
// scenario additionally checks real tab teardown ordering in Svelte.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import ts from 'typescript';
import { compileModule } from 'svelte/compiler';
let instance=0;
async function registry(){
 const source=readFileSync(new URL('../src/lib/keys/commands.svelte.ts',import.meta.url),'utf8');
 const js=ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText;
 const compiled=compileModule(js,{filename:'commands.svelte.js',generate:'server'}).js.code.replace("'svelte/internal/server'",JSON.stringify(import.meta.resolve('svelte/internal/server'))).replace(/(["'])\.\.\/recency\1/,JSON.stringify(new URL('../src/lib/recency.ts',import.meta.url).href));
 return (await import(`data:text/javascript;base64,${Buffer.from(compiled+`\n// ${instance++}`).toString('base64')}`)).commands;
}
const command=(id:string,title=id)=>({id,title,group:'test',run:()=>{}});
test('teardown with an older published snapshot preserves the incoming view commands',async()=>{
 const r=await registry();const leaveTasks=r.add(command('work.copy'));const old=r.all;
 const leaveIssues=r.add(command('issues.new'));r.all=old;leaveTasks();
 assert.ok(r.get('issues.new'));assert.equal(r.get('work.copy'),undefined);leaveIssues();assert.equal(r.all.length,0);
});
test('an outgoing owner cannot unregister a replacement command with the same ID',async()=>{
 const r=await registry();const leaveOld=r.add(command('tabs.next','old'));const leaveNew=r.add(command('tabs.next','new'));
 leaveOld();assert.equal(r.get('tabs.next')?.title,'new');leaveNew();assert.equal(r.all.length,0);
});

test('successful commands become recent once; failures and navigation helpers do not',async()=>{
 const r=await registry();
 r.add(command('first'),command('second'),{...command('hidden'),palette:false},{...command('failed'),run:async()=>{throw Error('failed');}});
 await r.get('first')!.run({list:null});await r.get('second')!.run({list:null});await r.get('first')!.run({list:null});
 await r.get('hidden')!.run({list:null});await assert.rejects(r.get('failed')!.run({list:null}));
 assert.deepEqual(r.recent,['first','second']);
});
