// Actual production app with synthetic RPC responses. Browsing never launches
// agents, opens a real terminal, writes configuration, or contacts GitHub.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const dist=path.resolve(fileURLToPath(new URL('../dist/',import.meta.url))),out=process.env.WORKSPACE_REVIEW_DIR||'/tmp/hivemind-workspace';await fs.mkdir(out,{recursive:true});
const server=http.createServer(async(req,res)=>{const file=path.resolve(dist,'.'+(req.url==='/'?'/index.html':req.url.split('?')[0]));if(!file.startsWith(dist+path.sep)){res.writeHead(403).end();return;}try{res.setHeader('Content-Type',file.endsWith('.js')?'text/javascript':file.endsWith('.css')?'text/css':file.endsWith('.svg')?'image/svg+xml':'text/html');res.end(await fs.readFile(file));}catch{res.writeHead(404).end();}});await new Promise(r=>server.listen(0,'127.0.0.1',r));
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1440,height:1050},reducedMotion:'reduce'});page.setDefaultTimeout(10000);const errors=[],calls=[];page.on('pageerror',e=>errors.push(e.message));
const base=`http://127.0.0.1:${server.address().port}/`,repo='/work/hivemind',other='/work/docs',now=new Date().toISOString();
let scenario='busy',fail=false,start='hive',scale=1,scope='',mode='pinned',linked=false,hidden=[],order=['brain','tasks','hive','config'],hold=null;
const task=(id,title,live,state='open')=>({id,title,prompt:title,agent:id==='review'?'copilot':'codex',repo,base:'main',baseCommit:'base123',branch:'task/'+id,worktree:repo+'/.worktrees/'+id,created:now,state,live,why:'Fixture state',activity:'Fixture progress'});
function tasks(){return scenario==='empty'?[]:[task('working','Implement update recovery','working'),task('review','Review session exports','idle'),task('merged','Remove alternate wordmark','stopped','merged')];}
function board(){return {started:false,concurrency:2,items:scenario==='empty'?[]:[{id:'queued',prompt:'Document repository budgets',repo,agent:'claude',state:'queued',created:now,updated:now},{id:'failed',prompt:'Check fixture permissions',repo,agent:'codex',state:'failed',note:'Fixture directory cannot be read',created:now,updated:now}]};}
function inbox(){return scenario==='empty'?[]:[{agent:'claude',session:'waiting',project:repo,title:'Review fixture access',state:'permission',exact:true,why:'Permission requested',since:now},{agent:'codex',session:'other',project:other,title:'Other project approval',state:'permission',exact:true,why:'Other project access',since:now},...(scenario==='attention'?[3,4].map(n=>({agent:'codex',session:'approval-'+n,project:repo,title:n===4?'Fourth approval':'Third approval',state:'permission',exact:true,why:'Fixture approval',since:now,pane:{session:'fixture',window:String(n),id:'%'+(10+n)}})):[]),...(linked?[{agent:'codex',session:'linked-working',project:repo+'/.worktrees/working',title:'Implement update recovery',state:'working',exact:true,why:'Fixture working',since:now,pane:{session:'fixture',window:'1',id:'%12'}}]:[])];}
await page.route('**/wails/custom.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
await page.route('**/wails/runtime',async route=>{
 const body=route.request().postDataJSON(),method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.',''),args=body.args?.args||[];calls.push({method,args});let result=null;
 switch(method){
 case 'SettingsService.All':result={values:Object.fromEntries(Object.entries({'startup.view':start,'startup.last':'tasks','sidebar.mode':mode,'sidebar.width':230,'ui.scale':scale,'ui.motion':'reduce','terminal.background':'none','views.order':order,'views.hidden':hidden}).map(([k,value])=>[k,{value,source:'ui'}])),problems:[],path:'/fixture/config.toml'};break;
 case 'SettingsService.Schema':result=[];break;
 case 'UserConfigService.Get':result={path:'/fixture/config.toml',keys:{'go.hive':['g z'],'go.tasks':['g r'],'go.brain':['g m'],'go.config':['g l']}};break;
 case 'OverviewService.Get':case 'OverviewService.GetProject':result={generatedAt:now,agents:[],daily:[],recent:[],tapEnabled:true};break;
 case 'UpdateService.Status':case 'UpdateService.CheckBackground':result={version:'v0.13.1',phase:'idle',newer:false,dev:false,canRestart:false,pendingRestart:false,targets:[],replaced:[]};break;
 case 'SessionsService.Directories':result=[repo,other];break;
 case 'SessionsService.ProjectFavourites':case 'TerminalService.List':case 'TerminalService.WorkspacePanes':case 'ConflictService.Find':case 'HiveService.List':case 'ReviewService.ForTask':case 'PipelineService.List':case 'CouncilService.List':result=[];break;
 case 'TaskService.List':if(hold)await hold;if(fail){await route.fulfill({status:500,body:'Fixture workspace read failed'});return;}result=tasks();break;
 case 'BoardService.Get':result=board();break;
 case 'InboxService.Get':result=inbox();break;
 case 'TeamService.History':result={teams:[],warnings:[]};break;
 case 'RecoveryService.State':result={revision:'fixture',saved:'',ui:{project:scope,active:'',tabs:[]},items:[],problem:'',decided:true,invalid:false};break;
 case 'RecoveryService.Current':result={tabs:[],ui:{project:scope,active:'',tabs:[]}};break;
 case 'HiveService.Route':result={agent:'codex',why:'Fixture',candidates:[]};break;
 case 'TaskService.Checks':result={command:'make test',ready:false,reason:'No required check has been run for this task',history:[]};break;
 case 'TaskService.Diff':result={tip:'tip-'+args[0],commits:['Fixture commit'],files:['src/fixture.go'],untracked:[],dirty:false,patch:'diff --git a/src/fixture.go b/src/fixture.go\n--- a/src/fixture.go\n+++ b/src/fixture.go\n@@ -1 +1 @@\n-old\n+new\n',truncated:false};break;
 case 'ReviewService.ReviewerFor':result={agent:'claude',why:'Fixture reviewer'};break;
 case 'IssueService.List':result={projects:[],warnings:[],updated:now};break;
 case 'IssueService.Drafts':case 'IssueService.SessionLinks':result=[];break;
 case 'IssueService.WorkCounts':result={total:0,active:0,queued:0,held:0,completed:0,discarded:0,failed:0};break;
 case 'BrainService.Status':result={vault:'/fixture/memory',notes:0,types:{},indexes:[],mappings:[]};break;
 case 'BrainService.Search':case 'BrainService.Health':case 'BrainService.For':case 'BrainService.Candidates':case 'BrainService.SweepCandidates':result=[];break;
 case 'BrainService.SweepStatus':result={on:false,running:0,queued:0,done:0,failed:0,costUsd:0,last:''};break;
 case 'BrainService.SweepLog':result={noGit:false,added:[],waiting:[],notWritten:[]};break;
 case 'KnowledgeService.List':result={entries:[],warnings:[],source:{name:'global',source:'/fixture/instructions.md',sourceExists:true,targets:[]},vault:'/fixture/memory'};break;
 case 'KnowledgeService.SyncStatus':result={scopes:[],checked:now,worker:'fixture',updated:0,errors:[]};break;
 case 'KnowledgeService.Drafts':result=[];break;
 case 'ConfigService.Instructions':result={scope:'global',files:[],agents:[]};break;
 }
 await route.fulfill({contentType:'application/json',body:JSON.stringify(result)});
});
const main=()=>page.getByRole('main'),tabs=()=>main().getByRole('tablist',{name:'Work sections'});
async function load(){await page.goto(base);await main().getByRole('heading',{name:'Work',exact:true}).waitFor();}
async function tab(name){await tabs().getByRole('tab',{name,exact:true}).click();}
async function screenshot(name){assert.equal(await main().evaluate(el=>el.scrollWidth<=el.clientWidth+1),true,name+': main content fits');const clipped=await main().locator('button').evaluateAll(nodes=>nodes.filter(n=>n.getClientRects().length&&n.scrollWidth>n.clientWidth+1).map(n=>n.textContent));assert.deepEqual(clipped,[],name+': buttons fit');await page.screenshot({path:out+'/'+name+'.png',fullPage:true});}
async function shortcut(key){await page.locator('main').focus();await page.keyboard.press('g');await page.keyboard.press(key);}
try{
 await load();await main().getByRole('region',{name:'Project work',exact:true}).waitFor();
 assert.equal(await page.getByRole('complementary',{name:'Sidebar',exact:true}).getByRole('button',{name:/^Work/}).count(),1,'one canonical Work navigation entry');
 const workrow=title=>main().getByRole('button',{name:title,exact:true});
 await workrow('Review session exports').getByText('Checks unknown',{exact:true}).waitFor();await workrow('Remove alternate wordmark').getByText('Integrated locally',{exact:true}).first().waitFor();await screenshot('busy-desktop');
 // Stable key IDs now enter the unified Work landing.
 await shortcut('r');assert.equal(await tabs().getByRole('tab',{name:'Tasks',exact:true}).getAttribute('aria-selected'),'true');
 await workrow('Review session exports').click();const selected=main().getByRole('complementary',{name:'The selected work'});await selected.getByText('Review session exports',{exact:true}).waitFor();
 await tab('Issues');await tab('Tasks');await selected.getByText('Review session exports',{exact:true}).waitFor();await page.waitForTimeout(5100);await selected.getByText('Review session exports',{exact:true}).waitFor();
 await workrow('Implement update recovery').click();await selected.getByRole('button',{name:/^Open terminal/}).click();await page.getByRole('alert').filter({hasText:'No existing agent pane found'}).waitFor();
 linked=true;await load();await workrow('Implement update recovery').click();await selected.getByRole('button',{name:/^Open terminal/}).click();assert.deepEqual(calls.filter(c=>c.method==='SessionsService.Jump').at(-1)?.args,['codex','linked-working'],'existing task opens its recorded pane');
 await load();for(const name of ['Issues','Teams','Tools']){await tab(name);await page.waitForTimeout(150);}await main().getByRole('tab',{name:'Pipelines',exact:true}).click();await main().getByRole('tab',{name:'Council',exact:true}).click();
 await shortcut('m');await main().getByRole('heading',{name:'Knowledge',exact:true}).waitFor();assert.equal(await main().getByRole('tab',{name:'Memories',exact:true}).getAttribute('aria-selected'),'true');
 await shortcut('l');await main().getByRole('heading',{name:'Knowledge',exact:true}).waitFor();assert.equal(await main().getByRole('tab',{name:'Instructions',exact:true}).getAttribute('aria-selected'),'true');
 await shortcut('z');await main().getByRole('heading',{name:'Work',exact:true}).waitFor();await tab('Tasks');
 fail=true;await page.getByRole('button',{name:'Retry work records',exact:true}).waitFor({timeout:7000});await workrow('Implement update recovery').waitFor();await screenshot('stale-retained');fail=false;await page.getByRole('button',{name:'Retry work records',exact:true}).click();
 scope=repo;await load();await main().getByText(/request in another project|requests in other projects/).waitFor();await screenshot('project-scope');await main().getByRole('button',{name:'Show all projects',exact:true}).click();
 for(const [width,height,textScale]of[[760,620,1],[390,844,1.6]]){scale=textScale;mode='rail';await page.setViewportSize({width,height});await load();await main().getByRole('region',{name:'Project work'}).waitFor();await screenshot('workspace-'+width+'-'+textScale);if(textScale>1){await main().getByRole('region',{name:'Project work'}).scrollIntoViewIfNeeded();await screenshot('workspace-large-current-work');await workrow('Review session exports').click();await selected.scrollIntoViewIfNeeded();await screenshot('workspace-large-evidence');}}
 scenario='attention';scope='';scale=1;await page.setViewportSize({width:1440,height:1050});await load();const attention=main().getByRole('region',{name:'Work attention'});assert.equal(await attention.getByText('Codex · Fourth approval',{exact:true}).count(),0);await attention.getByRole('button',{name:'Show all attention',exact:true}).focus();await page.keyboard.press('Enter');await attention.getByRole('button',{name:/Fourth approval/}).click();assert.deepEqual(calls.filter(c=>c.method==='SessionsService.Jump').at(-1)?.args,['codex','approval-4']);await attention.getByRole('button',{name:'Show fewer requests',exact:true}).focus();await page.keyboard.press('Enter');await page.waitForFunction(()=>document.activeElement?.textContent==='Show all attention');scenario='busy';
 start='last';scale=1;await load();assert.equal(await tabs().getByRole('tab',{name:'Tasks',exact:true}).getAttribute('aria-selected'),'true');
 start='hive';scope='';scenario='empty';await load();await main().getByText('Your next task starts here',{exact:true}).waitFor();await screenshot('empty');
 fail=true;await load();await page.getByRole('button',{name:'Retry work records',exact:true}).waitFor();assert.equal(await main().getByText('Your next task starts here',{exact:true}).count(),0,'failed initial read is not empty');await screenshot('initial-read-failure');
 assert.deepEqual(calls.filter(c=>/\.(Start|Assign|Merge|Discard|Run|StartAuto|StartDraft|Paste|Send|Create|SetKeys)$/.test(c.method)),[],'browsing never launches agents or mutates work');assert.deepEqual(errors,[]);console.log('PASS Work app integration: evidence, legacy keys/startup, preserved selection, tools, merged Knowledge labels, scope, failures, no implicit launches, desktop/narrow/160%.');

}catch(error){await page.screenshot({path:out+'/failure.png',fullPage:true});await fs.writeFile(out+'/failure.json',JSON.stringify({errors,calls,body:await page.locator('body').innerText()},null,2));throw error;}finally{await browser.close();await new Promise(r=>server.close(r));}
