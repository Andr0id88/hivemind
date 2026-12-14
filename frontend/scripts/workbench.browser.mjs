// Actual Work, queue, task inspector and tools; all RPC and sessions are
// synthetic. No provider execution, user files, GitHub writes or live terminals.
import assert from'node:assert/strict';import fs from'node:fs/promises';import{fileURLToPath}from'node:url';import{createServer}from'vite';
const{chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');const out=process.env.WORKBENCH_REVIEW_DIR||'/tmp/hivemind-workbench';await fs.mkdir(out,{recursive:true});const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});await server.listen();const base=`http://127.0.0.1:${server.httpServer.address().port}`;const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN,headless:true,args:['--no-sandbox','--disable-dev-shm-usage']}),page=await browser.newPage({viewport:{width:1600,height:1000},reducedMotion:'reduce'});page.setDefaultTimeout(12000);const errors=[],calls=[];page.on('pageerror',e=>errors.push(e.message));let fail=false,launchFail=false,empty=false,version=1;
const repo='/fixture/project',now='2026-11-04T13:00:00Z';const task=(id,title,live,state='open',project=repo)=>({id,title,prompt:title,agent:'codex',repo:project,base:'main',baseCommit:'base1',branch:'task/'+id,worktree:project+'/.worktrees/'+id,created:now,state,live,why:'',activity:'Editing fixture',checkReady:false});let records=[task('working','Improve project search','working'),task('review','Queue keyboard navigation','idle'),task('merged','Retain the selected issue','stopped','merged'),task('other','Other project task','idle','open','/fixture/other')];let items=[{id:'linked',prompt:'Queue keyboard navigation',taskId:'review',repo,agent:'codex',state:'running',created:now,updated:now},{id:'held',title:'Clarify empty-state messages',prompt:'Explain empty states accurately',repo,agent:'claude',state:'queued',held:true,issueUrl:'https://github.com/example/project/issues/7',dependencies:[],created:now,updated:now},{id:'failed',title:'Read queue settings',prompt:'Read queue settings',repo,agent:'codex',state:'failed',note:'Fixture preparation failed',created:now,updated:now}];let started=false,concurrency=2;
let holdWrite;
const writes = [];
await page.route(base+'/',r=>r.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import{mount}from'/node_modules/.vite/deps/svelte.js';import Fixture from '/scripts/fixtures/workbench.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(Fixture,{target:document.getElementById('app')});</script></body></html>`}));
await page.route('**/wails/custom.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
await page.route('**/src/lib/api/rpc.ts*',r=>r.fulfill({contentType:'text/javascript',body:`export const errText=e=>e.message;export const service=name=>async(method,...args)=>{const r=await fetch('/fixture-rpc',{method:'POST',body:JSON.stringify({name,method,args})});const value=await r.json();if(!r.ok)throw new Error(value.error);return value;};`}));
await page.route('**/fixture-rpc',async r=>{const{name,method,args}=r.request().postDataJSON();calls.push({name,method,args});let value=null,status=200;try{switch(name+'.'+method){
case'SettingsService.All':value={values:{},problems:[],path:'/fixture/settings'};break;case'SettingsService.Schema':value=[];break;case'UserConfigService.Get':value={keys:{},path:'/fixture/config'};break;
case'SessionsService.Directories':value=[repo];break;
case'TaskService.List':if(fail)throw Error('Fixture work read failed');value=empty?[]:records;break;
case'BoardService.Get':value={started,concurrency,items:empty?[]:items};break;
case'BoardService.SetStarted':started=args[0];break;case'BoardService.SetConcurrency':
  writes.push(args[0]);
  if (holdWrite) await holdWrite;
  concurrency=args[0]; break;
case'InboxService.Get':value=empty?[]:[{agent:'claude',session:'needs',project:repo,title:'Review instruction import',state:'permission',exact:true,why:'Permission requested',since:now,pid:1},{agent:'codex',session:'other-request',project:'/fixture/other',title:'Other request',state:'permission',exact:true,why:'Permission requested',since:now,pid:2}];break;
case'TaskService.Diff':value={tip:'tip'+version,commits:['Fixture commit '+version],files:['fixture.go'],untracked:[],dirty:false,patch:'diff --git a/fixture.go b/fixture.go\n--- a/fixture.go\n+++ b/fixture.go\n@@ -1 +1 @@\n-old\n+new\n',truncated:false};break;
case'TaskService.Checks':value={command:'make test',ready:false,reason:'No required check has been run for this task',history:[]};break;
case'ReviewService.ForTask':value=[];break;case'ReviewService.ReviewerFor':value={agent:'claude',why:'Independent provider'};break;
case'TeamService.History':value={teams:[],warnings:[]};break;
case'IssueService.List':value={projects:[],warnings:[],updated:now};break;case'IssueService.Drafts':case'IssueService.SessionLinks':value=[];break;
case'IssueService.WorkCounts':value={total:0,active:0,queued:0,held:0,completed:0,discarded:0,failed:0};break;
case'HiveService.List':case'PipelineService.List':case'CouncilService.List':case'TerminalService.List':case'TerminalService.WorkspacePanes':value=[];break;
case'HiveService.Route':value={agent:'codex',why:'Fixture',candidates:[]};break;
case'TrackRecordService.Get':value={rows:[],min:9};break;
case'TaskService.Start':{const t=task('new','New draft task','stopped');records.push(t);value=t;break;}
case'TerminalService.OpenWorkspace':case'TerminalService.Place':if(launchFail)throw Error('Fixture CLI unavailable');value='fixture-pane';break;
case'BoardService.Release':items=items.map(i=>i.id===args[0]?{...i,held:false}:i);break;
default:if(/Start|Run|Merge|Discard|Create|Save|Set|Send|Paste|Remove|Release/.test(method))throw Error('Unexpected mutation '+name+'.'+method);
}}catch(e){status=500;value={error:e.message};}await r.fulfill({status,contentType:'application/json',body:JSON.stringify(value)});});
const tabs=()=>page.getByRole('tablist',{name:'Work sections'}),row=name=>page.getByRole('button',{name,exact:true}),selected=()=>page.getByRole('complementary',{name:'The selected work'});async function tab(name){await tabs().getByRole('tab',{name,exact:true}).click();}async function refresh(){await row('Fixture refresh').click();await page.waitForTimeout(150);}async function shot(name){assert(await page.locator('main').evaluate(el=>el.scrollWidth<=el.clientWidth+1),name+' overflow');await page.screenshot({path:out+'/'+name+'.png'});}async function load(){await page.goto(base+'/');await page.getByLabel('Fixture ready').filter({hasText:'true'}).waitFor();}
try{
await load();assert.equal(await tabs().getByRole('tab',{name:'Tasks',exact:true}).getAttribute('aria-selected'),'true');await row('Improve project search').waitFor();assert.equal(await row('Queue keyboard navigation').count(),1,'task+board deduplicated');assert.equal(await row('Other project task').count(),0,'project boundary');await page.getByText('1 request in another project',{exact:true}).waitFor();await row('Queue keyboard navigation').click();await selected().getByText('No required check has been run for this task',{exact:false}).waitFor();await shot('workbench-desktop');
const scope=page.getByRole('button',{name:/Choose project scope/}).first();
const titleBox=await page.locator('.view-header h2').boundingBox(),scopeBox=await scope.boundingBox();
assert(scopeBox.x>titleBox.x+titleBox.width && scopeBox.y<titleBox.y+titleBox.height,'project scope sits beside Work');
const firstTask=await page.locator('.wrow').first().boundingBox();
assert(firstTask.y<page.viewportSize().height/2,'the first task is in the upper half even with requests in two projects');
const lastTask=await page.locator('.wrow').last().boundingBox();
assert(lastTask.y+lastTask.height<=page.viewportSize().height,'all five tasks are visible');
await page.locator('.context-help summary').click();
await page.getByText(/Plan the work/).waitFor();
await page.locator('.context-help summary').click();
// Keyboard follows semantic work rows, enters inspector, closes and returns.
await row('Queue keyboard navigation').focus();await page.keyboard.press('l');assert(await selected().evaluate(el=>el.contains(document.activeElement)));await page.keyboard.press('Escape');assert.equal(await page.evaluate(()=>document.activeElement?.getAttribute('aria-label')),'Queue keyboard navigation');assert.equal(await selected().isVisible(),false);await page.keyboard.press('l');await selected().waitFor();await page.keyboard.press('Escape');await page.keyboard.press('k');assert.notEqual(await page.evaluate(()=>document.activeElement?.getAttribute('aria-label')),'Queue keyboard navigation');await page.keyboard.press('j');
// Inspector section and task identity survive refresh and section switches.
await row('Queue keyboard navigation').click();await selected().getByRole('button',{name:'Checks',exact:true}).click();await selected().getByRole('region',{name:'Required task checks'}).waitFor();await tab('Issues');await tab('Tasks');await selected().getByRole('region',{name:'Required task checks'}).waitFor();version++;await refresh();await selected().getByRole('region',{name:'Required task checks'}).waitFor();await selected().getByRole('button',{name:'Changes',exact:true}).click();await selected().getByText('Fixture commit 2',{exact:false}).waitFor();
// Literal search, explicit queue actions and immutable held record details.
await page.getByRole('searchbox',{name:'Find work'}).fill('empty-state');assert.equal(await page.locator('.wrow:visible').count(),1);await row('Clarify empty-state messages').click();await selected().getByText('Held: adding this issue did not start dispatching.',{exact:true}).waitFor();await page.getByRole('searchbox',{name:'Find work'}).fill('');await row('Queue controls').click();await page.getByRole('region',{name:'Queue controls'}).getByText('Queue controls apply to all projects.',{exact:false}).waitFor();await page.getByRole('button',{name:/^Run queue/}).click();assert.equal(started,true);assert.equal(items.find(i=>i.id==='held').held,true,'starting queue never releases held work');await page.getByRole('button',{name:/^Pause queue/}).click();await row('Queue controls').click();
// A poll with the previous server value must not undo a choice being saved.
await row('Queue controls').click();
const write = Promise.withResolvers();
holdWrite = write.promise;
const first = page.waitForRequest(r => r.url().endsWith('/fixture-rpc') && JSON.parse(r.postData()).method === 'SetConcurrency');
await row('3 at a time').click();
await first;
// Observe a distinct board change to know the stale response actually rendered.
started = true;
await row('Fixture refresh').click();
await page.getByText(/Queue running · 2 concurrent slots/).waitFor();
started = false;
const pressed = await row('3 at a time').getAttribute('aria-pressed');
await row('4 at a time').click();
write.resolve();
holdWrite = null;
assert.equal(pressed, 'true', 'stale refresh reverted the pending queue limit');
await page.getByText(/4 concurrent slots/).waitFor();
assert.deepEqual(writes, [3,4], 'each pending choice is saved once, in order');
await shot('queue-limit');
await row('Queue controls').click();
// New task draft stays in Work across section switches; opening does no writes.
await row('New task').first().click();await page.getByRole('textbox',{name:'Prompt',exact:true}).fill('Keep this draft while exploring');await page.keyboard.press('Escape');await tab('Teams');await tab('Tasks');await row('New task').first().click();assert.equal(await page.getByRole('textbox',{name:'Prompt',exact:true}).inputValue(),'Keep this draft while exploring');await page.keyboard.press('Escape');
// Tools keep their own settings. Hidden work does not own queue shortcut or poll.
await tab('Tools');await page.getByRole('tab',{name:'Pipelines',exact:true}).click();await page.getByRole('tab',{name:'Council',exact:true}).click();const reads=calls.filter(c=>c.name==='TaskService'&&['List','Integration'].includes(c.method)).length;await page.waitForTimeout(5300);assert.equal(calls.filter(c=>c.name==='TaskService'&&['List','Integration'].includes(c.method)).length,reads,'no hidden task or integration polling');await tabs().getByRole('tab',{name:'Tools',exact:true}).focus();await page.keyboard.press(']');assert.equal(await tabs().getByRole('tab',{name:'Tasks',exact:true}).getAttribute('aria-selected'),'true','primary tab registry survives tools');
// Deep links keep task/project association and legacy landing aliases.
await row('Fixture task deep link').click();await selected().getByText('Other project task',{exact:true}).waitFor();records.push(task('late','Newly created queue task','stopped'));fail=true;await row('Fixture new task deep link').click();await row('Retry work records').waitFor();assert.equal(await page.getByText('That task is no longer available.',{exact:false}).count(),0,'read failure retains new task request');fail=false;await row('Retry work records').click();await selected().getByText('Newly created queue task',{exact:true}).waitFor();await row('Fixture board deep link').click();await selected().getByText('Explain empty states accurately',{exact:true}).waitFor();for(const name of ['Fixture legacy overview','Fixture legacy attention','Fixture legacy tasks']){await row(name).click();assert.equal(await tabs().getByRole('tab',{name:'Tasks',exact:true}).getAttribute('aria-selected'),'true');}
await row('Fixture task start').click();await page.getByRole('dialog',{name:'New task'}).waitFor();await page.waitForFunction(()=>document.activeElement?.getAttribute('aria-label')==='Prompt');await page.keyboard.press('Escape');await page.getByRole('dialog').waitFor({state:'hidden'});
// Retained failure stays visible; the current record is never replaced by empty.
fail=true;await refresh();await row('Retry work records').waitFor();await row('Improve project search').waitFor();await shot('workbench-retained-error');fail=false;await row('Retry work records').click();
for(const scale of [1,1.6]){await page.setViewportSize({width:390,height:844});await page.evaluate(v=>document.documentElement.style.setProperty('--ui-scale',String(v)),scale);await row('Queue keyboard navigation').click();await shot('workbench-narrow-'+scale);await selected().evaluate(el=>el.scrollIntoView({block:'start'}));assert(await selected().locator('.meta').first().evaluate(el=>el.scrollWidth<=el.clientWidth+1),'inspector metadata fits');await shot('workbench-inspector-'+scale);await selected().screenshot({path:out+'/workbench-inspector-complete-'+scale+'.png'});await selected().getByRole('button',{name:'Close inspector',exact:true}).click();assert.equal(await page.evaluate(()=>document.activeElement?.getAttribute('aria-label')),'Queue keyboard navigation');}
// Partial creation/launch failure cannot create a duplicate task on retry.
await page.setViewportSize({width:1600,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1'));launchFail=true;await row('New task').first().click();await page.getByRole('textbox',{name:'Prompt',exact:true}).fill('Make one task');await page.getByRole('button',{name:/^Start now/}).click();await page.getByText('Fixture CLI unavailable',{exact:false}).waitFor();await row('Retry start').click();assert.equal(calls.filter(c=>c.name==='TaskService'&&c.method==='Start').length,1,'retry does not recreate task');await page.keyboard.press('Escape');
assert.deepEqual(calls.filter(c=>['Merge','Discard','StartQueued','Send','Paste','Create','Release'].includes(c.method)),[],'browsing does not mutate work');
empty=true;await load();await page.getByText('Your next task starts here',{exact:true}).waitFor();fail=true;await load();await row('Retry work records').waitFor();assert.equal(await page.getByText('Your next task starts here',{exact:true}).count(),0,'failed initial read is unavailable');assert.deepEqual(errors,[]);console.log('PASS Work: scope/dedup, evidence, JK/L/Escape, durable inspector/draft, queue semantics, aliases, tools, failures, partial launch retry, narrow160%.');
}catch(e){await page.screenshot({path:out+'/failure.png'});await fs.writeFile(out+'/failure.json',JSON.stringify({errors,calls,body:await page.locator('body').innerText()},null,2));throw e;}finally{await browser.close();await server.close();}
