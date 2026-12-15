import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import ts from 'typescript';
import {terminalTargets} from '../src/lib/terminal-targets.ts';

let instance=0;
async function navigation(){
 // Exercise the real command handlers with controlled tmux replies and focus.
 const source=readFileSync(new URL('../src/lib/keys/global.ts',import.meta.url),'utf8').replace(/^import .*;\n/gm,'');
 const prefix=`
 import {settingsTools,toolKeywords} from "${new URL('../src/lib/settings-navigation.ts',import.meta.url).href}";
 import {groupName} from "${new URL('../src/lib/settings-model.ts',import.meta.url).href}";
 const AGENTS=[],VIEWS=[{id:"hive",name:"Work"},{id:"brain",name:"Knowledge"},{id:"overview",name:"Overview"},{id:"sessions",name:"Sessions"}];
 const openDictation=()=>{};
 const keys={modal:false};
 const nav={view:'settings',picker:null,palette:false,paletteMode:'prompts',workTab:'issues'};
 const scheduled=[];const setTimeout=f=>{scheduled.push(f);};
 const events=new EventTarget();const window=events;
 const focus=[];const document={activeElement:null,querySelector:s=>s==='main'?{contains:()=>false,focus:()=>focus.push('main')}:null};
 const commands={all:[],add(...items){this.all=items;return ()=>{};}};
 const notes=[];const note=s=>notes.push(s);const errText=e=>e.message;
 const terminals={tabs:[],active:'',isWorkspace(id){return this.tabs.some(t=>t.id===id&&t.kind==='workspace'&&t.status==='running');},panes:async()=>[],selectPane:async id=>{selected.push(id);},focusActive:()=>{focus.push('terminal');return true;}};
 const selected=[];
 const terminalTargets=globalThis.__terminalTargets;
 export const fixture={nav,keys,terminals,commands,events,scheduled,focus,notes,selected};
 `;
 const js=ts.transpileModule(prefix+source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText;
 (globalThis as any).__terminalTargets=terminalTargets;
 try{return await import(`data:text/javascript;base64,${Buffer.from(js+`\n// ${instance++}`).toString('base64')}`);}finally{delete (globalThis as any).__terminalTargets;}
}
const tab=(id:string,kind='codex')=>({id,kind,title:id,dir:'/repo',status:'running',error:''});
const pane=(id:string)=>({id,dir:'/repo'});
function deferred(){let resolve!:(value:any)=>void;const promise=new Promise(r=>resolve=r);return {promise,resolve};}

test('terminal command goes direct for zero/one destinations, asks for several actual panes',async()=>{
 const m=await navigation(),f=m.fixture;
 await m.switchTerminal();assert.equal(f.nav.view,'terminals');assert.equal(f.nav.picker,null);
 m.go('settings');f.terminals.tabs=[tab('one')];await m.switchTerminal();assert.equal(f.terminals.active,'one');assert.equal(f.nav.picker,null);
 m.go('settings');f.terminals.tabs=[tab('workspace','workspace')];f.terminals.panes=async()=>[pane('%1'),pane('%2')];await m.switchTerminal();assert.equal(f.nav.picker,'terminals');assert.equal(f.nav.view,'settings');assert.deepEqual(f.selected,[]);
 m.go('settings');f.terminals.panes=async()=>[pane('%1')];await m.switchTerminal();assert.equal(f.terminals.active,'workspace');assert.deepEqual(f.selected,['%1']);assert.equal(f.nav.view,'terminals');
});
test('Escape and subsequent navigation invalidate a pending terminal lookup',async()=>{
 for(const cancel of [(m:any)=>m.fixture.events.dispatchEvent(Object.assign(new Event('keydown'),{key:'Escape'})),(m:any)=>m.go('overview'),(m:any)=>{m.fixture.nav.issueDialog=true;},(m:any)=>{m.fixture.nav.navigationMenu=true;}]){
  const m=await navigation(),f=m.fixture,d=deferred();f.terminals.tabs=[tab('workspace','workspace')];f.terminals.panes=()=>d.promise;
  const pending=m.switchTerminal();cancel(m);d.resolve([pane('%1')]);await pending;assert.notEqual(f.nav.view,'terminals');assert.equal(f.nav.picker,null);assert.deepEqual(f.selected,[]);
 }
});
test('repeated switch requests share the pending lookup, and failures remain visible',async()=>{
 const m=await navigation(),f=m.fixture,d=deferred();let calls=0;
 f.terminals.tabs=[tab('workspace','workspace')];f.terminals.panes=()=>{calls++;return d.promise;};
 const pending=m.switchTerminal();await m.switchTerminal();assert.equal(calls,1);d.resolve([pane('%1')]);await pending;
 m.go('settings');f.terminals.panes=async()=>{throw Error('tmux unavailable');};await m.switchTerminal();assert.equal(f.nav.picker,'terminals');assert.match(f.notes[0],/tmux unavailable/);
});
test('late pane selection and deferred focus cannot steal a newer destination',async()=>{
 const m=await navigation(),f=m.fixture,d=deferred();f.terminals.tabs=[tab('workspace','workspace')];f.terminals.panes=async()=>[pane('%1')];f.terminals.selectPane=()=>d.promise;
 const pending=m.switchTerminal();await Promise.resolve();m.go('overview');d.resolve(undefined);await pending;assert.equal(f.nav.view,'overview');
 m.go('terminals');m.go('settings');for(const callback of f.scheduled)callback();assert.deepEqual(f.focus,['main']);
});
test('a newly opened dialog keeps focus instead of the terminal or main view',async()=>{
 for(const view of ['terminals','settings']){
  const m=await navigation(),f=m.fixture;
  m.go(view);
  f.keys.modal=true;
  for(const callback of f.scheduled)callback();
  assert.deepEqual(f.focus,[],view);
 }
});
test('board command chooses Workspace Queue and search fallback resets palette mode',async()=>{
 const m=await navigation(),f=m.fixture;m.registerGlobal();
 f.commands.all.find(c=>c.id==='go.board').run({list:null});assert.equal(f.nav.workTab,'tasks');assert.equal(f.nav.view,'hive');
 f.commands.all.find(c=>c.id==='view.filter').run({list:null});assert.equal(f.nav.paletteMode,'commands');assert.equal(f.nav.palette,true);
});
test('navigating away closes the Agent menu, so it cannot linger behind the new view',async()=>{
 const m=await navigation(),f=m.fixture;
 f.nav.agentMenu='opinion';m.go('settings');assert.equal(f.nav.agentMenu,'');
});
test('navigating away closes saved prompts and the prompt editor',async()=>{
 const m=await navigation(),f=m.fixture;
 f.nav.savedPrompts=true;f.nav.promptEditor={id:'',text:'x'};m.go('settings');
 assert.equal(f.nav.savedPrompts,false);assert.equal(f.nav.promptEditor,null);
});

test('legacy navigation and tool action IDs remain callable with their sections',async()=>{
 const m=await navigation(),f=m.fixture;m.registerGlobal();
 const run=(id:string)=>f.commands.all.find(c=>c.id===id).run({list:null});
 for(const id of ['go.tasks','go.board']) {f.nav.workTab='tools';run(id);assert.equal(f.nav.view,'hive');assert.equal(f.nav.workTab,'tasks');}
 run('hive.pipeline');assert.equal(f.nav.workTab,'tools');assert.equal(f.nav.hiveMode,'pipeline');
 run('go.brain');assert.equal(f.nav.view,'brain');run('go.config');assert.equal(f.nav.view,'config');
 run('go.hive');assert.equal(f.nav.view,'hive');
});

test('navigation menu command keeps the current view until a destination is chosen',async()=>{
 const m=await navigation(),f=m.fixture;m.registerGlobal();
 f.commands.all.find(c=>c.id==='navigation.menu').run({list:null});
 assert.equal(f.nav.navigationMenu,true);assert.equal(f.nav.view,'settings');assert.deepEqual(f.selected,[]);
 f.commands.all.find(c=>c.id==='go.brain').run({list:null});
 assert.equal(f.nav.view,'brain');assert.equal(f.nav.navigationMenu,false);
});

test('legacy destinations select the right hub section and close context dialog',async()=>{
 const m=await navigation(),f=m.fixture;
 m.go('analytics');assert.equal(f.nav.overviewTab,'usage');
 m.go('overview');assert.equal(f.nav.overviewTab,'live');
 m.go('commands');assert.equal(f.nav.sessionsTab,'activity');
 m.go('sessions');assert.equal(f.nav.sessionsTab,'conversations');
 for(const [tab,expected] of [['library','instructions'],['source','instructions'],['skills','skills'],['prompts','prompts']]){f.nav.configTab=tab;m.go('config');assert.equal(f.nav.knowledgeTab,expected);}
 m.go('brain');assert.equal(f.nav.knowledgeTab,'memories');
 f.nav.terminalContext=true;m.go('overview');assert.equal(f.nav.terminalContext,false);
});

test('settings tools open their own page without invoking an update or a build',async()=>{
 const m=await navigation(),f=m.fixture;m.registerGlobal();
 for(const [id,group] of [['updates.open','About'],['install.health','Health'],['settings.approvals','Approvals'],['settings.voice','Voice']]){
  f.nav.view='sessions';
  f.commands.all.find(c=>c.id===id).run({list:null});
  assert.equal(f.nav.view,'settings');assert.equal(f.nav.settingsGroup,group);
 }
});
