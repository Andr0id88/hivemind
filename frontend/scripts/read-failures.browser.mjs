// Actual App and views served by isolated Vite. Every service uses synthetic
// responses; no installed app, agents, terminal server or private files are used.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const out=process.env.FAILURE_REVIEW_DIR||'/tmp/hivemind-read-failures';await fs.mkdir(out,{recursive:true});
const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0,strictPort:false}});await server.listen();
const address=server.httpServer.address(),base=`http://127.0.0.1:${address.port}`;
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN || undefined,headless:true,args:['--no-sandbox']});
const now=new Date().toISOString();
const cases=[
 ['overview','overview','OverviewService.Get','account status'],
 ['sessions','sessions','SessionsService.List','sessions'],
 ['session-detail','sessions','SessionsService.Get','session details'],
 ['activity','commands','CommandsService.Search','activity'],
 ['analytics','analytics','AnalyticsService.Report','usage analytics'],
 ['memory','brain','BrainService.Search','memory notes'],
 ['memory-graph','brain','BrainService.Graph','memory graph'],
 ['memory-health','brain','BrainService.Health','memory health'],
 ['memory-agents','brain','BrainService.For','memory agent memory'],
 ['memory-candidates','brain','BrainService.Candidates','memory learning candidates'],
 ['memory-learning','brain','BrainService.SweepCandidates','memory sweep'],
 ['memory-failed-reads','brain','BrainService.SweepFailures','memory sweep failures'],
 ['library','config','KnowledgeService.List','Library files'],
 ['settings','settings','SettingsService.Schema','settings controls'],
 ['workspace','hive','TaskService.List','work records'],
 ['queue','hive','TaskService.List','work records','tasks'],
 ['issues','hive','IssueService.List','GitHub issues','issues'],
 ['teams','hive','TeamService.History','teams','teams'],
 ['teams-panes','hive','TerminalService.WorkspacePanes','teams','teams'],
 ['teams-server','hive','TeamService.Server','teams','teams'],
 ['review','hive','TeamService.History','teams','review'],
 ['runs','hive','HiveService.List','tool run history','tools','run'],
 ['council','hive','CouncilService.List','council history','tools','council'],
 ['pipelines','hive','PipelineService.List','pipeline history','tools','pipeline'],
 ['instructions','config','ConfigService.Instructions','instruction files','instructions'],
 ['source','config','SourceService.Status','shared instruction source','source'],
 ['skills','config','ConfigService.Skills','skills','skills'],
 ['connections','config','ConfigService.MCPServers','MCP configuration','mcp'],
 ['saved-prompts','config','PromptService.List','saved prompts','prompts'],
 ['corrections','config','CorrectionsService.Proposals','correction suggestions','rules'],
 ['terminal-output','terminals','TerminalService.Output','terminal output'],
];
try {
 for(const [name,start,target,what,section,mode] of cases){
  let fail=true;const calls=[],errors=[];
  const page=await browser.newPage({viewport:{width:1280,height:1000},reducedMotion:'reduce'});page.setDefaultTimeout(12000);page.on('pageerror',e=>errors.push(e.message));
  await page.route(base+'/',route=>route.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js';import App from '/src/App.svelte';import {nav} from '/src/lib/nav.svelte.ts';import {terminals} from '/src/lib/terminals.svelte.ts';import '/src/styles/tokens.css';import '/src/app.css';nav.view=${JSON.stringify(start)};nav.workTab=${JSON.stringify(start==='hive'?section||'overview':'overview')};nav.configTab=${JSON.stringify(start==='config'?section||'library':'library')};nav.hiveMode=${JSON.stringify(mode||'run')};mount(App,{target:document.getElementById('app')});${start==='terminals'?`terminals.recover([{id:'fixture-terminal',title:'Fixture terminal',dir:'/fixture',kind:'workspace',savedTab:'workspace'}],{active:'workspace',tabs:['workspace']});`:''}</script></body></html>`}));
  await page.route('**/wails/custom.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
  await page.route('**/wails/runtime',async route=>{
   const body=route.request().postDataJSON(),method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.',''),args=body.args?.args||[];calls.push({method,args});
   if(fail&&method===target){await route.fulfill({status:500,body:`Fixture unavailable: ${target}`});return;}
   let result=null;
   switch(method){
    case 'SettingsService.All':result={values:Object.fromEntries(Object.entries({'startup.view':start,'sidebar.mode':'rail','ui.scale':1,'ui.motion':'reduce','terminal.background':'none'}).map(([k,value])=>[k,{value,source:'ui'}])),problems:[],path:'/fixture/config.toml'};break;
    case 'SettingsService.Schema':result=[{key:'fixture.value',group:'Appearance',label:'Fixture setting',kind:'bool',default:false}];break;
    case 'UserConfigService.Get':result={keys:name==='settings'?{'view.retry':['alt+y']}:{},path:'/fixture/config.toml'};break;
    case 'OverviewService.Get':case 'OverviewService.GetProject':result={agents:[],recent:[],daily:[],generatedAt:now};break;
    case 'BoardService.Get':result={items:[],started:false,concurrency:2};break;
    case 'RecoveryService.State':result={revision:'fixture',items:[],decided:true,invalid:false,problem:'',ui:{tabs:[]}};break;
    case 'RecoveryService.Current':result={tabs:[],ui:{tabs:[]}};break;
    case 'AnalyticsService.Report':case 'AnalyticsService.ReportProject':result={byAgent:[],byProject:[],byModel:[],topCalls:[],total:{calls:0},priceAsOf:'2026-09-25'};break;
    case 'AnalyticsService.Budgets':result={repositories:[],from:now,to:now};break;
    case 'SessionsService.Directories':result=['/fixture/project'];break;
    case 'SessionsService.List':result=name==='session-detail'?[{agent:'claude',id:'fixture-session',title:'Fixture session',project:'/fixture',first:now,last:now,prompts:1}]:[];break;
    case 'SessionsService.Get':result={agent:'claude',id:'fixture-session',title:'Fixture session',project:'/fixture',first:now,last:now,prompts:1,promptList:[{at:now,text:'Fixture retained session content'}],answerList:[],resume:'claude -r fixture-session'};break;
    case 'CommandsService.Search':result={rows:[],counts:{total:0,failed:0,blocked:0,risky:0,writes:0},patterns:[],own:false};break;
    case 'BrainService.Status':result={vault:'/fixture/memory',notes:0,types:{},indexes:[],mappings:[]};break;
    case 'BrainService.SweepStatus':result={on:false,last:now,queued:0,failed:name==="memory-failed-reads"?1:0,nothing:0,done:0,dropped:0,droppedSessions:0,dropReasons:{},running:0,costUsd:0,atRisk:0,applied:0,waiting:0,lastError:'',otherSweeper:false};break;
    case 'BrainService.SweepLog':result={noGit:false,added:[],waiting:[],notWritten:[]};break;
    case 'BrainService.Graph':result={nodes:[],edges:[],broken:[],root:'/fixture/memory'};break;
    case 'HiveService.Route':result={agent:'claude',why:'Fixture',candidates:[]};break;
    case 'CouncilService.Plan':result={agents:[],synth:'',why:'Fixture',runs:0};break;
    case 'TeamService.History':result={teams:name.startsWith('teams')?[{id:'fixture-team',dir:'/fixture/project',goal:'Known team history',created:now,server:'fixture',members:[],reports:[]}]:[],warnings:[]};break;
    case 'TeamService.Server':result='fixture';break;
    case 'IssueService.List':result={projects:[],warnings:[],updated:now};break;
    case 'KnowledgeService.List':result={entries:[],warnings:[],source:{name:'global',source:'/fixture/instructions.md',sourceExists:true,targets:[]},vault:'/fixture/memory'};break;
    case 'KnowledgeService.SyncStatus':result={scopes:[],checked:now,errors:[]};break;
    case 'ConfigService.Instructions':result={scope:'global',files:[],agents:[]};break;
    case 'SourceService.Status':result={name:'global',source:'/fixture/instructions.md',sourceExists:true,targets:[]};break;
    case 'ConfigService.MCPServers':result={servers:[],errors:[]};break;
    case 'PromptService.List':result={dir:'/fixture/prompts',exists:true,prompts:[]};break;
    case 'TerminalService.Output':result={entries:[],missed:false};break;
    case 'InstallHealthService.Get':result={initialSetup:false};break;
    case 'SettingsService.Set':case 'SettingsService.Focus':case 'TerminalService.Resize':break;
    default:if(/\.(List|Search|Health|For|Candidates|SweepCandidates|SweepFailures|Get|Find|Roles|Presets|Directories|ProjectFavourites|Drafts|SessionLinks|Skills|Proposals|RuleTargets|WorkspacePanes|Waste|WasteProject)$/.test(method))result=[];
   }
   await route.fulfill({contentType:'application/json',body:JSON.stringify(result)});
  });
  try {
   await page.goto(base+'/');
   if(name==='memory-agents')await page.getByRole('tab',{name:'Agent context',exact:true}).click();
   if(['memory-candidates','memory-learning','memory-failed-reads'].includes(name))await page.getByRole('tab',{name:'Learning',exact:true}).click();
   if(name==='memory-failed-reads')await page.getByRole('button',{name:'1 failed',exact:true}).click();
   const failure=page.getByRole('alert',{name:'Could not load '+what,exact:true});await failure.waitFor();
   await failure.getByText(`Fixture unavailable: ${target}`,{exact:true}).waitFor();
   await failure.getByRole('button',{name:'Retry '+what,exact:true}).waitFor();
   if(name.startsWith('teams'))assert.equal(await page.getByLabel('Team summary',{exact:true}).count(),0,'an initial failed read must not claim zero teams, panes or reports');
   await page.screenshot({path:`${out}/${name}.png`,fullPage:true});
   if(name==='memory-health'||name==='runs'){
    const tabs=page.getByRole('tablist',{name:name==='memory-health'?'Knowledge sections':'Workspace tools'});
    await tabs.getByRole('tab',{name:name==='memory-health'?'Instructions':'Pipelines',exact:true}).click();
    const hiddenReads=calls.filter(c=>c.method===target).length;await page.getByRole('main').focus();await page.keyboard.press('Alt+r');await page.waitForTimeout(350);
    assert.equal(calls.filter(c=>c.method===target).length,hiddenReads,name+' hidden retained panel does not own retry');
    await tabs.getByRole('tab',{name:name==='memory-health'?'Memories':'Single run',exact:true}).click();await failure.waitFor();
   }
   if(name==='memory-failed-reads'){
    assert.equal(calls.filter(c=>c.method===target).length,1,'one request per failure list visit');
    await page.getByRole('list',{name:'Failed sessions'}).getByText('Failed sessions unavailable.').waitFor();
   }
   const before=calls.filter(c=>c.method===target).length;
   if(name==='library'||name==='workspace'){await page.setViewportSize({width:600,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));await failure.scrollIntoViewIfNeeded();assert.equal(await failure.evaluate(el=>el.scrollWidth<=el.clientWidth+1),true);await page.screenshot({path:`${out}/${name}-narrow160.png`,fullPage:true});}
   fail=false;await page.getByRole('main').focus();await page.keyboard.press(name==='settings'?'Alt+y':'Alt+r');
   await failure.waitFor({state:'hidden'});assert(calls.filter(c=>c.method===target).length>before,name+' retried failed read');
   if(name.startsWith('teams')){
    const summary=page.getByLabel('Team summary',{exact:true});await summary.waitFor();
    assert.equal(await summary.locator('strong').first().innerText(),'1');
    fail=true;await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')));await failure.waitFor();
    assert.equal(await summary.locator('strong').first().innerText(),'1','a later failure retains the last successful team count');
    await summary.getByText('Last known team history; refresh unavailable.',{exact:true}).waitFor();
    await failure.getByText('Previously loaded information is still shown and may be out of date.',{exact:true}).waitFor();
   }
   if(name==='memory-failed-reads'){
    await page.getByRole('list',{name:'Failed sessions'}).getByText('None failed.').waitFor();
   }
   if(name==='session-detail'){
    await page.getByText('Fixture retained session content',{exact:true}).waitFor();fail=true;
    await page.evaluate(async()=>{const {fresh}=await import('/src/lib/fresh.svelte.ts');fresh.rev++;});
    await failure.waitFor();await page.getByText('Fixture retained session content',{exact:true}).waitFor();
    await failure.getByText('Previously loaded information is still shown and may be out of date.',{exact:true}).waitFor();
    await page.screenshot({path:`${out}/session-detail-stale.png`,fullPage:true});fail=false;await failure.getByRole('button',{name:'Retry session details',exact:true}).focus();await page.keyboard.press('Enter');await failure.waitFor({state:'hidden'});await page.waitForFunction(()=>document.activeElement?.tagName==='MAIN');
   }
   assert(!calls.some(c=>/^(TaskService.Start|HiveService.Start|CouncilService.Ask|PipelineService.Start|TerminalService.(Open|Place|Send)|KnowledgeService.(Save|Apply)|DeveloperService.Restart)$/.test(c.method)),name+' retry did not mutate');
   assert.deepEqual(errors,[],name+' browser errors');
   console.log('PASS '+name);
  }catch(e){await page.screenshot({path:`${out}/${name}-failure.png`,fullPage:true});await fs.writeFile(`${out}/${name}-failure.json`,JSON.stringify({errors,calls,body:await page.locator('body').innerText()},null,2));throw e;}
  finally {await page.close();}
 }
 console.log('PASS: every top-level view and Knowledge/Work section exposes failed reads and keyboard retry. '+out);
}finally{await browser.close();await server.close();}
