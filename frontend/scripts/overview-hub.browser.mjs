// Actual Overview, Analytics, agent menu and context dialog; read-only fixture RPC.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
import {svelte} from '@sveltejs/vite-plugin-svelte';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const out=process.env.OVERVIEW_REVIEW_DIR||'/tmp/overview-hub';await fs.mkdir(out,{recursive:true});
const vite=await createServer({configFile:false,plugins:[svelte()],root:fileURLToPath(new URL('../',import.meta.url)),optimizeDeps:{include:['svelte']},server:{host:'127.0.0.1',port:0},clearScreen:false});await vite.listen();
const url=`http://127.0.0.1:${vite.httpServer.address().port}/`;
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN,headless:true,args:['--no-sandbox']});const page=await browser.newPage({viewport:{width:1440,height:1100},reducedMotion:'reduce'});page.setDefaultTimeout(12000);const errors=[],calls=[];page.on('pageerror',e=>errors.push(e.message));
const at='2026-11-04T11:59:00Z', now=new Date().toISOString();
const warning='2 unrecognized records; 1 malformed record. Possible local format change or incomplete data; readings may be incomplete. This does not establish that a CLI update caused it.';
const makeAgent=(id,name,windows,extra={})=>({id,name,found:true,probed:true,binary:'/fixture/bin/'+id,version:'fixture',plan:'',quotaFrom:'session files',windows,today:{tokens:12345,cacheReadPct:22,sessions:2},skipped:0,...extra});
const window=(state,usedPct,observedAt=at,extra={})=>({name:'5h',label:'5 hour',state,usedPct,observedAt,resetsAt:'2026-11-04T15:00:00Z',pace:.3,unlimited:false,used:0,limit:0,forecast:{enough:false,perHour:0,beforeReset:false},...extra});
const status={generatedAt:at,lastScan:at,agents:[makeAgent('claude','Claude Code',[window('live',42)],{quotaFrom:'statusline tap'}),makeAgent('codex','Codex',[window('stale',65,'2026-11-04T10:00:00Z')],{formatWarning:warning}),makeAgent('copilot','Copilot CLI',[])],daily:[{Date:'2026-11-03',Tokens:{claude:1234,codex:2345}}],recent:[{agent:'codex',id:'recent',project:'/fixture/repo',model:'fixture-model',last:at,calls:4,tokens:12000}],tapEnabled:true};
let items=[
 {agent:'claude',session:'claude-main',project:'/fixture/repo',title:'Permission for a reviewed change',pid:101,pane:{id:'%1',socket:'hivemind'},state:'permission',since:at,exact:true,why:'Waiting for explicit tool approval',activity:'Tool approval requested',context:{tokens:164000,limit:200000,at:now,stale:false,source:'Latest request input, including cache'}},
 {agent:'codex',session:'codex-main',project:'/fixture/repo',title:'Implementing the Overview hub',pid:102,pane:{id:'%2',socket:'hivemind'},state:'working',since:at,exact:true,why:'Observed process',activity:'Editing dashboard components',plan:{done:3,total:5,current:'Verify keyboard paths'},running:[{kind:'task',label:'Browser regression fixtures',since:at,activity:'Running tests'}],context:{tokens:64000,limit:128000,at:now,stale:false,source:'Reported context'}},
 {agent:'copilot',session:'copilot-main',project:'/fixture/other',title:'Reviewing the release notes',pid:103,state:'idle',since:at,exact:true,why:'Turn ended',context:{at:'',stale:false,reason:'This source does not report current context usage'}},
];
let discovery={error:'',observedAt:at,stale:false,limited:false};
let unlinked=[],screenState='ready';
let failures=new Set(),target={agent:'codex',session:'codex-main',pane:'%2',tab:''};
let tasks=[{id:'checked',title:'Recorded browser checks',repo:'/fixture/repo',state:'open',checkReady:true,checkReason:'Required command passed for current revisions',live:'stopped',created:at},{id:'merged',title:'Restore recovery safeguards',repo:'/fixture/repo',state:'merged',integrationSha:'abcdef123456',live:'stopped',created:at}];
const total={key:'claude',agents:['claude'],input:10000,output:2000,cacheRead:8000,cacheWrite:500,calls:8,sessions:2,cost:.32,unpriced:0,cacheHitPct:40};
await page.route(url,r=>r.fulfill({contentType:'text/html',body:`<html><head><meta name="viewport" content="width=device-width,initial-scale=1"></head><body><div id="app"></div><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js';import App from '/scripts/fixtures/overview-hub.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(App,{target:document.getElementById('app')});</script></body></html>`}));
await page.route('**/src/lib/terminals.svelte.ts*',r=>r.fulfill({contentType:'text/javascript',body:`import {service} from '/src/lib/api/rpc.ts';export const terminals={active:'fixture-tab',tabs:[{id:'fixture-tab',status:'running'}],context:()=>service('TerminalService')('Context'),workspace:async()=>({id:'fixture-tab'}),focusActive:()=>document.getElementById('terminal-focus')?.focus()};`}));
await page.route('**/src/lib/api/rpc.ts*',r=>r.fulfill({contentType:'text/javascript',body:`export const errText=e=>e.message;export const service=name=>async(method,...args)=>{const r=await fetch('/fixture-rpc',{method:'POST',body:JSON.stringify({name,method,args})});if(!r.ok)throw Error(await r.text());return r.json()};`}));
await page.route('**/fixture-rpc',async route=>{const {name,method,args}=route.request().postDataJSON();calls.push({name,method,args});if(failures.has(name+'.'+method))return route.fulfill({status:500,body:'Fixture source is unreachable'});let value=[];
 if(name==='SettingsService'&&method==='All')value={values:{},problems:[],path:''};
 if(name==='OverviewService')value=status;
 if(name==='InboxService')value=items;
 if(name==='BoardService')value={items:[],started:false};
 if(name==='TaskService')value=tasks;
 if(name==='SessionsService'&&method==='LiveDiscovery')value=discovery;
 if(name==='SessionsService'&&method==='UnlinkedTerminals')value=unlinked;
 if(name==='SessionsService'&&method==='UnlinkedTerminalSnapshot')value={text:'Independent Codex screen '+args[0]+'\nVerifying the actual tmux output',columns:120,rows:40,capturedAt:at};
 if(method==='UnlinkedTerminalSnapshot'&&args[0]==='terminal-one'){
  if(screenState==='busy')value={busy:true,unavailable:'Terminal list is busy; waiting for refresh'};
  if(screenState==='ended')value={unavailable:'Terminal changed or ended'};
  if(screenState==='new')value={...value,text:'Refreshed screen for terminal-one'};
 }
 if(name==='SessionsService'&&method==='TerminalSnapshot')value={text:'fixture terminal output\n'+Array.from({length:24},(_,i)=>`line ${i} · read-only output`).join('\n'),columns:120,rows:40,capturedAt:at};
 if(name==='SessionsService'&&method==='Get')value={agent:'codex',id:'codex-main',project:'/fixture/repo',title:'Current session detail',first:at,last:at,prompts:0,promptList:[],resume:'codex resume fixture',live:{pid:102,pane:{id:'%2',socket:'hivemind',session:'fixture'}}};
 if(name==='InstallHealthService')value={initialSetup:false,items:[]};
 if(name==='TerminalService'&&method==='Context')value={dir:'/fixture/repo',...target};
 if(name==='TerminalService'&&method==='List')value=[{id:'direct-tab',pid:101}];
 if(name==='PairService')value=false;
 if(name==='AnalyticsService'){
  if(method==='Report'||method==='ReportProject')value={from:at,to:at,days:args[0],byAgent:[total],byProject:[{...total,key:'/fixture/repo'}],byModel:[{...total,key:'fixture-model'}],topCalls:[],total,priceAsOf:'2026-01-01',priceFrom:'Fixture pricing'};
  if(method==='Budgets')value={from:at,to:'2026-11-09T00:00:00Z',repositories:[],priceAsOf:'2026-01-01'};
  if(method==='Markdown'||method==='MarkdownProject')value='Fixture usage report';
 }
 await route.fulfill({contentType:'application/json',body:JSON.stringify(value)});
});
// Input can finish before the browser sends the RPC. Watch the request
// before acting, then poll the actual view with a synchronous predicate.
async function checkJump(method, expected, act) {
 const navigation = await page.evaluateHandle(async () => (await import('/src/lib/nav.svelte.ts')).nav);
 try {
  const [response] = await Promise.all([
   page.waitForResponse(r => {
    if (!r.url().endsWith('/fixture-rpc')) return false;
    const call = r.request().postDataJSON();
    return call.name === 'SessionsService' && call.method === method;
   }),
   act(),
  ]);
  assert(response.ok(), method + ' succeeded');
  assert.deepEqual(response.request().postDataJSON().args, expected, method + ' targets the requested terminal');
  await page.waitForFunction(nav => nav.view === 'terminals', navigation);
 } finally {
  await navigation.dispose();
 }
}
const refresh=()=>page.getByRole('button',{name:'Refresh live fixture'}).click();
const running=page.getByRole('list',{name:'Running agents, those that need you first'});
try{
 await page.goto(url);await running.getByText('Implementing the Overview hub',{exact:true}).waitFor();
 await page.getByText('Recorded browser checks',{exact:true}).waitFor({state:'hidden'}); // waiting request takes priority over checks
 assert.equal(await page.getByRole('button',{name:'List',exact:true}).getAttribute('aria-pressed'),'true','readable list is the default');
 const rowGeometry=await page.locator('.grid.list>li').first().evaluate(el=>{const summary=el.querySelector('.session-summary').getBoundingClientRect(),screen=el.querySelector('.session-capture').getBoundingClientRect();return{left:summary.left,summaryEnd:summary.right,previewStart:screen.left,previewWidth:screen.width}});
 assert(rowGeometry.previewStart>=rowGeometry.summaryEnd&&rowGeometry.previewWidth>500,'wide session card places readable terminal beside its summary');
 const columns=await page.locator('.overview-columns').evaluate(el=>{const main=el.querySelector('.primary').getBoundingClientRect(),controls=el.querySelector('.control-column').getBoundingClientRect();return{mainEnd:main.right,controlsStart:controls.left};});assert(columns.controlsStart>columns.mainEnd,'workspace controls occupy the right column');
 const controls=page.getByRole('complementary',{name:'Workspace controls'});
 const codex=controls.getByRole('article',{name:'Codex capacity'}),copilot=controls.getByRole('article',{name:'Copilot CLI capacity'});
 assert.equal(await controls.getByText('Codex',{exact:true}).filter({visible:true}).count(),1,'one provider heading for activity and account quota');
 await codex.getByText('1 active',{exact:true}).waitFor();await codex.getByText('65% used').waitFor();
 await copilot.getByText('1 active',{exact:true}).waitFor();
 assert.equal(await page.getByRole('button',{name:'New terminal',exact:true}).count(),1);
 await page.screenshot({path:out+'/live-control-center.png',fullPage:true});
 const expand=running.getByRole('button',{name:/^Expand terminal preview/}).first();
 await expand.focus();await page.keyboard.press('Enter');
 const enlarged=page.getByRole('dialog',{name:/^Terminal preview:/});
 await enlarged.waitFor();
 assert(await enlarged.evaluate(el=>el.contains(document.activeElement)),'expanded terminal has keyboard focus after the popover opens');
 await page.keyboard.press('Escape');await enlarged.waitFor({state:'hidden'});
 await page.waitForFunction(()=>document.activeElement?.getAttribute('aria-label')?.startsWith('Expand terminal preview'));
 await page.getByRole('button',{name:'Focus',exact:true}).click();
 await running.getByRole('button',{name:/Codex Working Implementing/}).click();
 await page.getByText('1 task has passing recorded checks.').waitFor();assert.equal(await page.getByText(/Reported plan: 3 of 5/).count(),1);
 await page.getByText('Quota unavailable',{exact:true}).waitFor();assert.equal(await page.getByText('0% used',{exact:true}).count(),0);
 assert.equal(await page.locator('.sources summary').count(),1);await page.locator('.sources summary').focus();await page.keyboard.press('Enter');await page.getByText(warning,{exact:true}).waitFor();assert.equal(await page.getByText(/next.*session will report/i).count(),0);
 await page.screenshot({path:out+'/live-desktop.png',fullPage:true});
 for(const width of [1440,2560]){
  await page.setViewportSize({width,height:1100});
  const geometry=await page.locator('.focus-layout').evaluate(e=>{const b=e.getBoundingClientRect(),i=e.querySelector('.inspector').getBoundingClientRect();return{right:b.right,left:b.left,width:b.width,inspector:i.width,end:i.right}});
  assert(await page.locator('.overview-columns').evaluate(el=>el.getBoundingClientRect().width)>width-160,'Overview uses the available workspace width across live work and controls');assert(Math.abs(geometry.end-geometry.right)<2,'inspector fills remaining width');assert(geometry.inspector>geometry.width-320,'roster leaves remaining width for the selected session');
  await page.screenshot({path:`${out}/focus-${width}.png`,fullPage:true});
 }
 await page.getByRole('button',{name:'Grid',exact:true}).click();assert.equal(await page.locator('.grid>li').count(),3);await page.screenshot({path:out+'/all-sessions-wide.png',fullPage:true});
 await page.getByRole('button',{name:'Focus',exact:true}).click();await page.getByRole('region',{name:'Selected session'}).getByText('Implementing the Overview hub',{exact:true}).waitFor();
 await page.setViewportSize({width:1440,height:1100});
 const saved=items;
 items=[{...items[1],pane:undefined,discovery:'codex-daemon'}];discovery={error:'',observedAt:at,stale:false,limited:true};
 unlinked=[{id:'terminal-one',agent:'codex',project:'/fixture/repo',pane:{id:'%9',socket:'hivemind'}},{id:'terminal-two',agent:'codex',project:'/fixture/other',pane:{id:'%10',socket:'hivemind'}}];
 await refresh();const terminalScreens=page.getByRole('region',{name:'Terminals without a conversation link'});
 await terminalScreens.getByText('Independent Codex screen terminal-one',{exact:false}).waitFor();
 await terminalScreens.getByText('Independent Codex screen terminal-two',{exact:false}).waitFor();
 // Re-entering the foreground requests a frame immediately, just like a scheduled poll.
 const pane=terminalScreens.locator('[data-terminal-thumbnail]').first();
 const forceRead=async state=>{
  screenState=state;
  const done=page.waitForResponse(response=>{
   const request=response.request();
   if(!request.url().endsWith('/fixture-rpc'))return false;
   const {method,args}=request.postDataJSON();
   return method==='UnlinkedTerminalSnapshot'&&args[0]==='terminal-one';
  });
  await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')));
  await (await done).finished();
  await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
 };
 const height=(await pane.locator('.screen').boundingBox()).height;
 await forceRead('busy');
 await pane.screenshot({path:out+'/busy.png'});
 assert.match(await pane.innerText(),/Independent Codex screen terminal-one/,'a busy refresh keeps the previous screen');
 assert.equal((await pane.locator('.screen').boundingBox()).height,height,'the preview stays in place');
 assert.match(await pane.getAttribute('title'),/Last snapshot/);
 screenState='new';
 await pane.getByText('Refreshed screen for terminal-one').waitFor({timeout:3500});
 assert.doesNotMatch(await pane.getAttribute('title'),/Last snapshot/);
 // Age a good capture past the grace period without delaying the test suite.
 await page.evaluate(()=>{const now=performance.now.bind(performance);performance.now=()=>now()+16000;});
 try{
  await forceRead('busy');
  await pane.getByText(/Terminal list is busy/).waitFor();
  assert.equal(await pane.locator('pre').count(),0,'a busy list cannot keep old content indefinitely');
 }finally{await page.evaluate(()=>{delete performance.now;});}
 await forceRead('ready');
 await pane.getByText('Independent Codex screen terminal-one',{exact:false}).waitFor();
 await forceRead('ended');
 await pane.getByText('Terminal changed or ended',{exact:true}).waitFor();
 assert.equal(await pane.locator('pre').count(),0,'an ended terminal clears immediately');
 await forceRead('busy');
 assert.equal(await pane.locator('pre').count(),0,'a busy read cannot revive an ended terminal');
 await forceRead('ready');
 await pane.getByText('Independent Codex screen terminal-one',{exact:false}).waitFor();
 assert.equal(await page.getByRole('region',{name:'Selected session'}).locator('[data-terminal-thumbnail]').count(),0,'physical panes are not falsely linked to a daemon conversation');
 await terminalScreens.getByRole('button',{name:'Open terminal preview for Codex terminal %9',exact:true}).focus();
 await checkJump('JumpUnlinkedTerminal', ['terminal-one'], () => page.keyboard.press('Enter'));
 await page.evaluate(async()=>{(await import('/src/lib/keys/global.ts')).go('overview')});
 await page.screenshot({path:out+'/codex-independent-terminals.png',fullPage:true});
 failures.add('SessionsService.UnlinkedTerminals');await refresh();await page.getByRole('alert',{name:'Could not load terminal screens'}).waitFor();
 assert.equal(await terminalScreens.locator('[data-terminal-thumbnail]').count(),2,'failed refresh retains the last screens');
 failures.clear();await refresh();
 await page.getByRole('button',{name:'Toggle project fixture'}).click();await terminalScreens.getByRole('heading',{name:'Codex terminal %10',exact:true}).waitFor({state:'hidden'});
 await page.setViewportSize({width:390,height:844});await page.screenshot({path:out+'/codex-independent-narrow.png',fullPage:true});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
 await page.setViewportSize({width:1440,height:1100});await page.getByRole('button',{name:'Toggle project fixture'}).click();
 unlinked=[];items=saved;await refresh();
 const knownItems=items;items=[];discovery={error:'Fixture daemon unavailable',observedAt:'0001-01-01T00:00:00Z',stale:true,limited:true};await refresh();
 const discoveryFailure=page.getByRole('alert',{name:'Could not load Codex discovery'});await discoveryFailure.waitFor();
 await codex.getByText('Not verified',{exact:true}).waitFor();
 assert.equal(await page.getByText(/No running agents in this scope/).count(),0,'failed discovery must not claim empty live work');
 assert.equal(await page.getByText('No waiting requests were reported in this scope.').count(),0,'failed discovery must not claim no attention');
 assert(!await discoveryFailure.innerText().then(t=>t.includes('Previously loaded information')),'zero observation date is not retained evidence');
 items=knownItems;discovery={error:'',observedAt:at,stale:false,limited:false};await refresh();await discoveryFailure.waitFor({state:'hidden'});
 for(const invalid of [-1,null]){status.agents[0].windows[0].usedPct=invalid;await page.getByRole('button',{name:'Refresh status fixture'}).click();await page.getByRole('article',{name:'Claude Code capacity'}).getByText('No valid observation',{exact:true}).waitFor();assert.equal(await page.getByText('NaN% used',{exact:true}).count(),0);}status.agents[0].windows[0].usedPct=42;
 status.agents[0].windows[0].resetsAt=at;status.agents[1].windows[0].state='unknown';await page.getByRole('button',{name:'Refresh status fixture'}).click();await page.getByText('Window reset; awaiting a new reading',{exact:true}).waitFor();await page.getByText('No valid observation',{exact:true}).waitFor();assert.equal(await page.getByText('0% used',{exact:true}).count(),0,'reset and unknown are never zero');status.agents[0].windows[0].resetsAt='2026-11-04T15:00:00Z';status.agents[1].windows[0].state='stale';await page.getByRole('button',{name:'Refresh status fixture'}).click();
 await checkJump('Jump', ['claude', 'claude-main'], () =>
  page.locator('.attention-strip').getByRole('button',{name:'Open terminal',exact:true}).click());
 await page.evaluate(async()=>{const {go}=await import('/src/lib/keys/global.ts');go('overview');await new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)))});
 const live=page.getByRole('tab',{name:'Live',exact:true});await live.focus();await page.keyboard.press('ArrowRight');await page.getByRole('heading',{name:'Most expensive calls'}).waitFor();assert.equal(await page.getByRole('heading',{name:'Overview',exact:true}).count(),1);
 await page.getByRole('button',{name:'30 days',exact:true}).click();await page.waitForFunction(()=>document.querySelector('[aria-pressed="true"]')?.textContent==='30 days');
 await page.getByRole('img',{name:'Tokens per day by agent'}).waitFor();assert(calls.some(c=>c.name==='AnalyticsService'&&c.method==='Report'&&c.args[0]===30));
 await page.getByRole('button',{name:'Lose status fixture'}).click();await page.getByRole('heading',{name:'Most expensive calls'}).waitFor();await page.getByRole('alert',{name:'Could not load daily history'}).waitFor();
 await page.screenshot({path:out+'/usage-desktop.png',fullPage:true});
 await page.getByRole('button',{name:'Refresh status fixture'}).click();await live.click();
 failures.add('ConflictService.Find');failures.add('InboxService.Get');await refresh();await page.getByRole('alert',{name:'Could not load live sessions'}).waitFor();await page.getByRole('alert',{name:'Could not load worktree conflicts'}).waitFor();await running.getByText('Implementing the Overview hub',{exact:true}).waitFor();assert.equal(await page.getByText(/No running agents in this scope/).count(),0);
 failures.clear();await refresh();await page.getByRole('alert',{name:'Could not load live sessions'}).waitFor({state:'hidden'});
 await page.getByRole('button',{name:'Toggle project fixture'}).click();await running.getByText('Reviewing the release notes',{exact:true}).waitFor({state:'hidden'});await page.getByRole('region',{name:'Recent sessions'}).waitFor();
 await copilot.getByText('No active session reported',{exact:true}).waitFor();
 await codex.getByText('65% used').waitFor();
 failures.add('OverviewService.GetProject');await page.getByRole('button',{name:'Refresh status fixture'}).click();await page.getByRole('alert',{name:'Could not load project history'}).waitFor();await page.getByRole('region',{name:'Recent sessions'}).waitFor();failures.clear();await page.getByRole('button',{name:'Retry project history'}).click();
 await page.getByRole('button',{name:'List',exact:true}).click();
 for(const width of [800,390]){await page.setViewportSize({width,height:1100});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));await page.screenshot({path:`${out}/live-${width}-160.png`,fullPage:true});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'Live fits narrow large-text layout');await page.getByRole('tab',{name:'Usage & history',exact:true}).click();await page.getByRole('heading',{name:'Most expensive calls'}).waitFor();await page.screenshot({path:`${out}/usage-${width}-160.png`,fullPage:true});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'Usage fits narrow large-text layout');await live.click();}
 await page.setViewportSize({width:1440,height:1100});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1'));
 assert.equal(calls.filter(c=>c.name==='TerminalService'&&c.method==='Context').length,0,'Closed dialog performs no terminal probing');
 await page.getByRole('button',{name:'Context fixture',exact:true}).click();const dialog=page.getByRole('dialog',{name:'Active terminal context'});await dialog.getByText(/64.*128.*50%/).waitFor();assert.equal(await dialog.getByText('High context',{exact:true}).count(),0,'other session in same project cannot leak into active pane');
 target={agent:'codex',session:'unmatched',pane:'%2',tab:''};await dialog.getByText('Context unavailable',{exact:true}).waitFor();assert.equal(await dialog.getByRole('meter').count(),0,'explicit unmatched session never falls back to pane');
 target={agent:'claude',session:'',pane:'',tab:'direct-tab'};await dialog.getByText(/164.*200.*82%/).waitFor();
 items[0].context={tokens:190000,limit:200000,at:'2026-01-01T00:00:00Z',stale:true,source:'Prior request'};await page.evaluate(async()=>{const {inbox}=await import('/src/lib/inbox.svelte.ts');await inbox.refresh()});await dialog.getByText('Last observed',{exact:true}).waitFor();assert.equal(await dialog.getByText('High context',{exact:true}).count(),0);
 await page.setViewportSize({width:390,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));await page.screenshot({path:out+'/context-narrow.png',fullPage:true});assert(await dialog.evaluate(e=>e.scrollWidth<=e.clientWidth+1));await page.keyboard.press('Escape');await dialog.waitFor({state:'hidden'});assert.equal(await page.locator('#terminal-focus').evaluate(e=>e===document.activeElement),true);
 await page.setViewportSize({width:1440,height:1100});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1'));await page.getByRole('button',{name:'Agent menu fixture'}).click();await page.getByRole('button',{name:'x Context details for this session'}).waitFor();await page.keyboard.press('x');await dialog.waitFor();await page.getByRole('dialog',{name:'Agent',exact:true}).waitFor({state:'hidden'});assert.equal(await page.evaluate(async()=>(await import('/src/lib/nav.svelte.ts')).nav.view),'terminals','Agent context action uses production navigation');await page.keyboard.press('Escape');await dialog.waitFor({state:'hidden'});assert.equal(await page.getByRole('dialog',{name:'Agent',exact:true}).count(),0,'closing context must not reveal the previous Agent menu');
 await page.getByRole('button',{name:'Session details fixture'}).click();const session=page.getByRole('region',{name:'Session fixture'});await session.getByText('Context 50%',{exact:true}).waitFor();const probes=calls.filter(c=>c.name==='TerminalService'&&c.method==='Context').length;await session.getByText('Context 50%',{exact:true}).click();await session.getByText(/64.0k tokens of 128.0k reported capacity/).waitFor();assert.equal(calls.filter(c=>c.name==='TerminalService'&&c.method==='Context').length,probes,'session details reuse exact session observations without pane polling');
 assert.deepEqual(errors,[]);assert.equal(calls.filter(c=>/Open|Place|Launch|Execute|Set|Compact/.test(c.method)).length,0,'fixture never launches/configures agents');console.log('PASS Overview hub: real sources, warning disclosure, retained failures, project scope, keyboard tabs, null-status analytics, all charts/filters, responsive large-text, exact context matching/dialog/focus/menu. '+out);
}catch(e){console.error(errors,await page.locator('body').innerText());await page.screenshot({path:out+'/failure.png',fullPage:true});throw e}finally{await browser.close();await vite.close()}
