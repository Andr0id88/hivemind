// Build first. Serves only this worktree's dist; all RPCs are fixtures.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const dist = path.resolve(fileURLToPath(new URL('../dist/',import.meta.url)));
const output = process.env.SIDEBAR_HOVER_REVIEW_DIR || '/tmp/hivemind-sidebar-hover';
await fs.mkdir(output,{recursive:true});
const server = http.createServer(async (req,res) => {
  const file=path.resolve(dist, '.'+(req.url==='/'?'/index.html':req.url.split('?')[0]));
  if (!file.startsWith(dist+path.sep)) { res.writeHead(403).end(); return; }
  try { res.setHeader('Content-Type',file.endsWith('.js')?'text/javascript':file.endsWith('.css')?'text/css':file.endsWith('.png')?'image/png':file.endsWith('.svg')?'image/svg+xml':'text/html'); res.end(await fs.readFile(file)); }
  catch { res.writeHead(404).end(); }
});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser = await chromium.launch({ executablePath:process.env.BROWSER_BIN||undefined,headless:true,args:['--no-sandbox'] });
const page = await browser.newPage({viewport:{width:1440,height:1100},reducedMotion:'reduce',hasTouch:true});
const errors=[], calls=[],requests=[];
page.on('pageerror',e=>errors.push(e.message));
const project='/work/platform/developer-experience-and-automation';
let mode='pinned',scale=1,width=230,custom=false,missing=false,failInbox=false;
let providerScenario='',noLive=false,terminalCase='';const snapshotArgs=[];
let inboxGate=null,releaseInbox=null,showFailedWork=false,failBoard=false,failTasks=false;
let noNotes=false,interactive=false,failJump=false,unlinked=false;
const now=new Date().toISOString(),reset=new Date(Date.now()+2*3600000).toISOString(),weeklyReset=new Date(Date.now()+6*86400000+8*3600000).toISOString();
const agents=['claude','codex','copilot'].map((id,i)=>({id,name:['Claude','Codex','Copilot'][i],found:true,probed:true,binary:id,version:'fixture',plan:'',quotaFrom:'fixture',today:{tokens:100,cacheReadPct:0,sessions:1},skipped:0,
  windows:[{name:i===2?'premium':'5h',label:i===2?'premium':'5h',state:'live',usedPct:[42,28,71][i],used:0,limit:0,unlimited:false,observedAt:now,resetsAt:reset,pace:-1,forecast:{enough:false,perHour:0}}]}));
function providerAgents() {
  if (!providerScenario) return missing ? agents.map((a,i)=>({...a,windows:i===0?[{...a.windows[0],state:'reset'}]:i===1?null:a.windows,error:i===2?'Could not read provider':undefined})) : agents;
  return agents.map((agent,index)=>{
    const period=['5h','7d','premium'][index];
    const window={...agent.windows[0],name:period,label:period,usedPct:48,resetsAt:new Date(Date.now()+(6*24+8)*3600000).toISOString()};
    if(providerScenario==='quiet') window.state=index===1?'live':'reset';
    if(providerScenario==='stale') {window.state='stale';window.observedAt=new Date(Date.now()-90*60000).toISOString();}
    if(providerScenario==='unknown') {window.state='unknown';window.usedPct=-1;}
    if(providerScenario==='no-reset') {window.resetsAt=index===0?'':index===1?'invalid-date':undefined;}
    if(providerScenario==='unlimited') {window.unlimited=true;window.state='reset';window.resetsAt=new Date(Date.now()-3*24*3600000).toISOString();}
    return {...agent,windows:[window],error:providerScenario==='error'?'Fixture provider read failed':undefined};
  });
}
const waiting=[{agent:'claude',session:'s1',project,title:'Review sidebar permission request',pid:1,state:'permission',since:now,exact:true,why:'Permission requested for a network check'},
  {agent:'codex',session:'s2',project,title:'Review completed project selector',pid:2,state:'idle',since:now,exact:true,why:'Turn completed'}];
await page.route('**/wails/custom.js',route=>route.fulfill({status:200,contentType:'text/javascript',body:''}));
await page.route('**/wails/runtime',async route=>{
  const body=route.request().postDataJSON();
  const method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.','');
  calls.push(method);requests.push({method,args:body.args.args}); let result=null;
  switch(method) {
    case 'SettingsService.All': result={values:Object.fromEntries(Object.entries({ 'startup.view':terminalCase?'settings':'terminals','sidebar.mode':mode,'sidebar.width':width,'ui.scale':scale,'ui.workspace_background':'off','terminal.background':'none','ui.motion':'reduce','views.order':custom?['brain','terminals','hive']:[],'views.hidden':custom?['analytics']:[] }).map(([k,value])=>[k,{value,source:'ui'}])),problems:[],path:'/fixture/config.toml'};break;
    case 'BoardService.Get':
      if(failBoard){await route.fulfill({status:500,body:'Fixture failed-work read error'});return;}
      result={started:false,concurrency:2,items:showFailedWork?[{id:'failed-record',prompt:'Recorded check failure',repo:project,agent:'codex',pinned:true,state:'failed',note:'Verification exited 1',created:now,updated:now}]:[]};break;
    case 'PreviewService.History':result={sets:[{id:'image-set',title:'Sidebar layout review',created:now,pick:false,items:[{name:'review.png',title:'Layout',kind:'image',mime:'image/png',source:'/fixture/review.png'}]},{id:'doc-set',title:'Release notes',created:now,pick:false,items:[{name:'release.md',title:'Release notes',kind:'doc',mime:'text/markdown',source:'/fixture/release.md'}]}],problems:[]};break;
    case 'PreviewService.Open':result={id:body.args.args[0],title:'Release notes',created:now,pick:false,items:[{name:'release.md',title:'Release notes',kind:'doc',mime:'text/markdown',source:'/fixture/release.md'}]};break;
    case 'PreviewService.Doc':result='# Release notes\nSelected document content.';break;
    case 'PreviewService.Thumb':result={mime:'image/svg+xml',data:Buffer.from('<svg xmlns="http://www.w3.org/2000/svg" width="160" height="90"><rect width="160" height="90" fill="#12232d"/><text x="12" y="48" fill="#9cc6d5">Layout preview</text></svg>').toString('base64')};break;
    case 'PreviewService.Excerpt':result='Release notes\nA clearer navigation and memory workspace.';break;
    case 'SessionsService.List':case 'SessionsService.ListProject':result=[{agent:'codex',id:'recent-1',project,title:'Inspect the memory layout',first:now,last:now,prompts:4}];break;
    case 'SessionsService.Jump':if(failJump){await route.fulfill({status:500,body:'Fixture terminal has ended'});return;}break;
    case 'TerminalService.OpenWorkspace':result={id:'fixture-workspace',title:'Workspace',dir:project};break;
    case 'SessionsService.Get':result={agent:body.args.args[0],id:body.args.args[1],project,title:'Selected conversation',first:now,last:now,prompts:1,promptList:[{at:now,text:'Selected exact session'}],resume:''};break;
    case 'BrainService.Note':result={path:body.args.args[0],name:'terminal',title:'Selected terminal note',description:'',type:'reference',modified:now,text:'Selected saved memory.',links:[],backlinks:[]};break;
    case 'TaskService.Diff':result={tip:'fixture',commits:[],files:[],untracked:[],dirty:false,patch:'',truncated:false};break;
    case 'TaskService.Checks':result={command:'',ready:false,reason:'No checks recorded',history:[]};break;
    case 'ReviewService.ForTask':result=[];break;
    case 'BrainService.Status':result={vault:'/fixture/vault',notes:4,types:{reference:4},indexes:[],mappings:[]};break;
    case 'BrainService.Search':result=noNotes?[]:[{path:'terminal.md',name:'terminal',title:'Keep terminal chrome minimal',description:'Keep the working terminal clear and put options in Settings.',type:'preference',modified:now},{path:'release.md',name:'release',title:'Verify before releasing',description:'Check the built result before shipping.',type:'workflow',modified:now}];break;
    case 'BrainService.Health':result=[{kind:'dead-link',path:'notes.md',text:'A linked note is missing',fix:'Review the target'}];break;
    case 'BrainService.SweepLog':{
      const noOp={id:'already-known',state:'applied',description:'Already present, nothing saved',path:'known.md',reason:'already in known.md',commit:'',appliedAt:now,created:now};
      result={noGit:false,added:noNotes?[noOp]:[noOp,
        {id:'undone-learning',state:'undone',description:'Reverted learning',path:'undone.md',commit:'undone',appliedAt:now},
        {id:'older-learning',state:'applied',description:'Older saved learning',path:'old.md',commit:'older',appliedAt:new Date(Date.parse(now)-120000).toISOString()},
        {id:'learned-1',state:'applied',description:'Keep terminal chrome minimal',path:'terminal.md',commit:'latest',appliedAt:now},
        {id:'duplicate-learning',state:'applied',description:'Earlier version of terminal note',path:'terminal.md',commit:'previous',appliedAt:new Date(Date.parse(now)-30000).toISOString()},
        {id:'learned-2',state:'applied',description:'Verify before releasing',path:'review.md',commit:'second',appliedAt:new Date(Date.parse(now)-60000).toISOString()},
      ],waiting:[],notWritten:[]};break;
    }
    case 'BrainService.Graph':result={nodes:[0,1,2,3].map(i=>({path:`note-${i}.md`,name:`Note ${i}`,title:`Note ${i}`,type:'reference',folder:'fixture',index:i===0,problems:[]})),edges:[1,2,3].map(i=>({from:'note-0.md',to:`note-${i}.md`,kind:'link'})),broken:[]};break;
    case 'SessionsService.LiveDiscovery':result={error:'',observedAt:now,stale:false,limited:false};break;
    case 'SettingsService.Schema': result=[];break;
    case 'UserConfigService.Get': result={path:'/fixture/config.toml',keys:{'go.hive':['g z']}};break;
    case 'OverviewService.Get': case 'OverviewService.GetProject': result={generatedAt:now,lastScan:now,agents:providerAgents(),daily:[],recent:[],tapEnabled:true};break;
    case 'InboxService.Get':
      if(inboxGate) await inboxGate;
      if(failInbox){await route.fulfill({status:500,body:'Fixture read failure'});return;}
      result=interactive?[{...waiting[0],pane:{id:'%8',socket:'fixture',session:'fixture',window:'@1'}},{...waiting[1],pane:{id:'%9',socket:'fixture',session:'fixture',window:'@1'}},{...waiting[1],session:'outside',title:'External editor session'}]:noLive?[]:terminalCase?[waiting[0],{...waiting[1],pane:{id:'%9',socket:'fixture',session:'fixture',window:'@1'}},...(terminalCase==='ambiguous'?[{...waiting[1],session:'ambiguous',pane:{id:'%9',socket:'fixture',session:'fixture',window:'@1'}}]:[]),{...waiting[1],session:'external-collision',title:'External tmux session',pane:{id:'%9',socket:'',session:'external',window:'@1'}}].filter(i=>terminalCase!=='unmapped'||i.session!=='s2'):waiting;break;
    case 'SessionsService.Directories': result=[project,'/work/hivemind'];break;
    case 'TaskService.List':if(failTasks){await route.fulfill({status:500,body:'Fixture task read failure'});return;}result=interactive?[{id:'task-one',title:'Inspect focused task',prompt:'Verify layout',agent:'codex',repo:project,base:'main',baseCommit:'fixture',branch:'fixture',worktree:project,created:now,state:'open',live:'idle',why:'Waiting',activity:''}]:[];break;
    case 'SessionsService.ProjectFavourites':case 'TerminalService.List':case 'ConflictService.Find':case 'HiveService.List':result=[];break;
    case 'TeamService.History':result={teams:[],warnings:[]};break;
    case 'RecoveryService.State':result={revision:'fixture',saved:'',ui:{project:'',active:'',tabs:[]},items:[],problem:'',decided:true,invalid:false};break;
    case 'RecoveryService.Current':result=terminalCase?{tabs:[{id:'fixture-workspace',kind:'workspace',title:'Workspace',dir:project,savedTab:'fixture-workspace'}],ui:{project:'',active:'fixture-workspace',tabs:['fixture-workspace']}}:{tabs:[],ui:{project:'',active:'',tabs:[]}};break;
    case 'TerminalService.Output':result={entries:[],missed:false};break;
    case 'TerminalService.WorkspacePanes':result=terminalCase?[{id:'%9',window:1,index:0,windowName:'Fixture',active:true,windowActive:true,dir:project,command:'codex',agent:'codex',session:''}]:[];break;
    case 'SessionsService.UnlinkedTerminals':result=unlinked?[{id:'physical-codex',agent:'codex',project,pane:{id:'%10',socket:'fixture',session:'fixture',window:'@2'}}]:[];break;
    case 'SessionsService.UnlinkedTerminalSnapshot':result={text:'Unlinked Codex physical pane output',columns:80,rows:24,capturedAt:now};break;
    case 'SessionsService.JumpUnlinkedTerminal':break;
    case 'SessionsService.TerminalSnapshot':snapshotArgs.push(body.args.args);result={text:interactive?'Snapshot '+body.args.args[1]:'mapped Codex snapshot',columns:80,rows:24,capturedAt:now};break;
    case 'HiveService.Route':result={agent:'codex',why:'Fixture',candidates:[]};break;
  }
  await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(result)});
});
const base=`http://127.0.0.1:${server.address().port}/`;
const side=()=>page.getByRole('complementary',{name:mode==='pinned'?'Sidebar':'Expanded sidebar',exact:true});
async function load(){await page.goto(base);if(terminalCase)await page.getByRole('heading',{name:'Settings',exact:true}).waitFor();else await page.getByRole('button',{name:/New terminal/}).first().waitFor();}
async function openOverlay(){await page.keyboard.press('Control+Shift+b');await page.getByRole('complementary',{name:'Expanded sidebar',exact:true}).waitFor();}

const tooltip=()=>page.locator('.agent-peek');
const provider=()=>side().locator('.provider').first();
async function assertFits(){const b=await tooltip().boundingBox(),v=page.viewportSize();assert(b&&b.x>=0&&b.y>=0&&b.x+b.width<=v.width+1&&b.y+b.height<=v.height+1,'tooltip fits viewport');}
try {
 agents[0].windows.push({...agents[0].windows[0],name:'7d',label:'7 day',usedPct:18,resetsAt:weeklyReset});
 await load();await provider().focus();await page.keyboard.press('Escape');await page.waitForTimeout(350);assert.equal(await tooltip().count(),0,'Escape cancels delayed focus preview');await page.getByRole('main').focus();await provider().hover();await page.mouse.move(900,900);await page.waitForTimeout(400);assert.equal(await tooltip().count(),0,'passing over a provider does not open a delayed preview');await provider().hover();await tooltip().waitFor();await assertFits();
 assert.equal(await provider().getAttribute('title'),null,'native tooltip removed');
 assert.equal(await tooltip().locator('.reset time').count(),2,'Claude hover shows actual reset times for both windows');
 assert.deepEqual(await tooltip().locator('.reset time').evaluateAll(items=>items.map(el=>el.getAttribute('datetime'))),[reset,weeklyReset],'each window retains its own reset');
 for(const time of await tooltip().locator('.reset time').all())assert.match(await time.innerText(),/\d{2}:\d{2}/,'weekly and short windows include actual clock time');
 assert.match(await tooltip().innerText(),/42% used/);assert.match(await tooltip().innerText(),/18% used/);assert.match(await tooltip().innerText(),/Resets in/);assert.equal(await tooltip().locator('button,a,input,[tabindex]').count(),0,'preview is read-only');
 await page.screenshot({path:output+'/agent-desktop.png'});
 await tooltip().hover();await page.waitForTimeout(500);assert.equal(await tooltip().count(),1,'pointer can travel into preview');await page.keyboard.press('Escape');await tooltip().waitFor({state:'hidden'});
 await provider().focus();await page.keyboard.press('Tab');await provider().focus();await tooltip().waitFor();await page.keyboard.press('Escape');await tooltip().waitFor({state:'hidden'});await page.waitForTimeout(400);assert.equal(await tooltip().count(),0,'Escape stays dismissed while focus remains');assert(await provider().evaluate(el=>document.activeElement===el));
 await page.keyboard.press('Enter');await page.getByRole('dialog',{name:'Claude usage',exact:true}).waitFor();assert.equal(await tooltip().count(),0);await page.keyboard.press('Escape');await page.getByRole('dialog').waitFor({state:'hidden'});assert(await provider().evaluate(el=>document.activeElement===el));
 await page.mouse.move(900,900);await page.getByRole('main').focus();const heading=side().getByRole('button',{name:'All agent usage. Open Usage & history',exact:true});await heading.focus();await tooltip().waitFor();assert.equal(await tooltip().locator('section').count(),3);assert.equal(await tooltip().locator('.window').count(),3,'combined preview shows one primary period per provider, never summed capacity');await page.screenshot({path:output+'/combined-desktop.png'});await page.keyboard.press('Enter');await page.getByRole('tab',{name:'Usage & history',exact:true,selected:true}).waitFor();assert.equal(await tooltip().count(),0);
 agents[0].windows.splice(1);
 for(const scenario of ['quiet','stale','unknown','unlimited','error']){
  providerScenario=scenario;await load();await provider().hover();await tooltip().waitFor();const text=await tooltip().innerText();assert.match(text,scenario==='quiet'?/Reset/:scenario==='stale'?/Last seen/:scenario==='unknown'?/Unknown/:scenario==='unlimited'?/Unlimited/:/Unavailable/);assert.equal(await tooltip().locator('.track').count(),scenario==='stale'?1:0);if(scenario==='quiet')assert(!text.includes('0%'));await page.mouse.move(900,900);await page.getByRole('main').focus();
 }
 // Stale usage retains its supplied countdown and exact time for every provider.
 providerScenario='stale';await load();
 for(const [index,name]of ['claude','codex','copilot'].entries()){
  await page.mouse.move(1000,900);await page.getByRole('main').focus();await side().locator('.provider').nth(index).hover();await tooltip().waitFor();
  assert.match(await tooltip().innerText(),/Reported reset in 6d/);assert.match(await tooltip().innerText(),/Last seen/);
  assert.equal(await tooltip().locator('.reset time').count(),1);assert.match(await tooltip().locator('.reset time').innerText(),/\d{2}:\d{2}/);
  await page.screenshot({path:output+'/reset-stale-'+name+'.png'});await page.keyboard.press('Escape');
 }
 providerScenario='unlimited';await load();await provider().hover();await tooltip().waitFor();assert.match(await tooltip().innerText(),/Reported count reset passed/);assert(!/Resets in -/.test(await tooltip().innerText()));await page.keyboard.press('Escape');
 providerScenario='no-reset';await load();
 for(let index=0;index<3;index++){
  await page.mouse.move(1000,900);await page.getByRole('main').focus();await side().locator('.provider').nth(index).hover();await tooltip().waitFor();
  assert.match(await tooltip().innerText(),/Reset time unavailable/);assert.equal(await tooltip().locator('.reset time').count(),0,'absent or invalid date is never invented');await page.keyboard.press('Escape');
 }
 providerScenario='';await load();
 const navCases=[['Overview',/running/],['Work',/Queue paused/],['Terminals',/No terminal is attached/],['Browse previews',/Sidebar layout review/],['Sessions',/Inspect the memory layout/],['Knowledge',/health finding/],['Settings',/Appearance & motion/]];
 for(const [name,expected]of navCases){
  await page.mouse.move(1000,900);await page.getByRole('main').focus();
  const row=side().getByRole('button',{name,exact:true});await row.hover();await tooltip().waitFor();await page.waitForTimeout(500);assert.match(await tooltip().innerText(),expected);await assertFits();
  assert(await tooltip().getByRole('button',{name:'Open '+(name==='Browse previews'?'Previews':name),exact:true}).isVisible(),'each navigation preview has a direct open action');
  if(name==='Knowledge'){
   assert.equal(await tooltip().locator('canvas,.memory-mini,.graph').count(),0,'no miniature vault animation');assert(!calls.includes('BrainService.Graph'),'hover never loads the graph');
   const learning=tooltip().locator('.row strong');
   assert.deepEqual(await learning.allTextContents(),['Keep terminal chrome minimal','Verify before releasing'],'Knowledge preview shows readable recently changed notes');
  }
  await page.screenshot({path:output+'/view-'+name.toLowerCase().replaceAll(' ','-')+'.png'});
  await page.keyboard.press('Escape');await tooltip().waitFor({state:'hidden'});
 }
 noNotes=true;await side().getByRole('button',{name:'Knowledge',exact:true}).focus();await tooltip().waitFor();await tooltip().getByText('No saved notes yet.',{exact:true}).waitFor();assert.equal(await tooltip().locator('.row strong').count(),0,'empty vault is shown honestly');await page.keyboard.press('Escape');noNotes=false;
 await side().getByRole('button',{name:'Browse previews',exact:true}).focus();await tooltip().waitFor();assert.equal(await tooltip().locator('img').count(),1);assert.match(await tooltip().innerText(),/A clearer navigation/);await page.keyboard.press('Enter');await page.getByRole('dialog',{name:'Previews',exact:true}).waitFor();assert.equal(await tooltip().count(),0,'opening view dismisses peek');await page.keyboard.press('Escape');
 for(const scenario of ['unique','ambiguous','unmapped']){
  terminalCase=scenario;await load();const before=snapshotArgs.length;await side().getByRole('button',{name:'Terminals',exact:true}).hover();await tooltip().waitFor();
  if(scenario==='unique'){await tooltip().getByText('mapped Codex snapshot',{exact:true}).first().waitFor();assert.match(await tooltip().innerText(),/Active pane/);assert(snapshotArgs.slice(before).some(a=>a[1]==='s2'),'unique workspace pane is captured');}
  else{await tooltip().getByText('The active terminal has no unique session mapping. Open Terminals to return to it.',{exact:true}).waitFor();await page.waitForTimeout(250);assert(!snapshotArgs.slice(before).some(a=>a[1]==='s2'||a[1]==='ambiguous'),'ambiguous mapping never captures either candidate');assert(!/Shell workspace/.test(await tooltip().innerText()),'known Codex pane is not mislabeled a shell');}
  assert.match(await tooltip().innerText(),/External tmux terminal/,'external server identity is distinct');await page.keyboard.press('Escape');
 }
 terminalCase='';await load();
 failTasks=true;await page.mouse.move(1000,900);await page.getByRole('main').focus();await side().getByRole('button',{name:'Work',exact:true}).hover();await tooltip().waitFor();await page.waitForTimeout(500);assert.match(await tooltip().innerText(),/Tasks unavailable/);assert(!/No open tasks/.test(await tooltip().innerText()),'failed read is not empty work');await page.keyboard.press('Escape');failTasks=false;
 // Hover is strictly read-only; direct activation below is the only navigation side effect.
 assert(!calls.some(m=>/\.(Jump|OpenWorkspace)$/.test(m)),'hover never switches a terminal');
 interactive=true;terminalCase='multiple';await load();
 const peek=(name)=>page.getByRole('dialog',{name:name+' preview',exact:true});
 const terminalTrigger=()=>side().getByRole('button',{name:'Terminals',exact:true});
 await terminalTrigger().focus();await peek('Terminals').waitFor();await page.keyboard.press('Tab');
 assert(await peek('Terminals').getByRole('button',{name:'Open Review sidebar permission request',exact:true}).evaluate(e=>document.activeElement===e),'Tab enters the first item');
 await page.mouse.move(1000,900);await page.waitForTimeout(500);assert(await peek('Terminals').isVisible(),'keyboard focus keeps preview open after pointer leaves');
 await page.keyboard.press('Escape');assert(await terminalTrigger().evaluate(e=>document.activeElement===e),'Escape restores sidebar trigger focus');
 await page.getByRole('main').focus();await terminalTrigger().hover();await peek('Terminals').waitFor();
 await peek('Terminals').getByRole('button',{name:'Open terminal preview for Review completed project selector',exact:true}).waitFor();
 assert.equal(await peek('Terminals').getByRole('button',{name:/^Open terminal preview for/}).count(),2,'both mapped terminals have clickable snapshots');
 assert.match(await peek('Terminals').innerText(),/Outside tmux · Open session details/,'unmapped session does not promise a terminal');
 await page.screenshot({path:output+'/interactive-terminals.png'});
 const expandTerminal=peek('Terminals').getByRole('button',{name:'Expand terminal preview for Review completed project selector',exact:true});await expandTerminal.focus();await page.keyboard.press('Enter');const expandedTerminal=page.getByRole('dialog',{name:'Terminal preview: Review completed project selector',exact:true});await expandedTerminal.waitFor();await expandedTerminal.locator('.screen').hover();await page.waitForTimeout(700);assert(await expandedTerminal.isVisible()&&await peek('Terminals').isVisible(),'pointer entering expanded top-layer keeps sidebar preview mounted');await page.keyboard.press('Tab');assert(await expandedTerminal.evaluate(el=>el.contains(document.activeElement)),'expanded preview retains keyboard focus');await page.screenshot({path:output+'/interactive-terminal-expanded.png'});await page.keyboard.press('Escape');await expandedTerminal.waitFor({state:'hidden'});await page.waitForFunction(()=>document.activeElement?.getAttribute('aria-label')==='Expand terminal preview for Review completed project selector');assert(await peek('Terminals').isVisible(),'expanded snapshot closes back into its sidebar preview');

 failJump=true;const targetRow=peek('Terminals').getByRole('button',{name:'Open Review completed project selector',exact:true});await targetRow.focus();await page.keyboard.press('Enter');await peek('Terminals').getByRole('alert').waitFor();assert.match(await peek('Terminals').getByRole('alert').innerText(),/Fixture terminal has ended/);assert(await targetRow.evaluate(e=>document.activeElement===e),'failed keyboard activation retains its retry target');failJump=false;
 await peek('Terminals').getByRole('button',{name:'Open terminal preview for Review completed project selector',exact:true}).click();await peek('Terminals').waitFor({state:'hidden'});
 assert.deepEqual(requests.filter(r=>r.method==='SessionsService.Jump').map(r=>r.args),[['codex','s2'],['codex','s2']],'click targets the selected second terminal, including retry');
 assert(calls.includes('TerminalService.OpenWorkspace'),'successful jump uses existing workspace mechanism');
 await load();await side().getByRole('button',{name:'Browse previews',exact:true}).focus();await peek('Previews').waitFor();await page.keyboard.press('Tab');await page.keyboard.press('Tab');
 assert(await peek('Previews').getByRole('button',{name:'Open preview Release notes',exact:true}).evaluate(e=>document.activeElement===e));await page.keyboard.press('Enter');
 await page.getByRole('dialog',{name:'Previews',exact:true}).waitFor();assert.deepEqual(requests.filter(r=>r.method==='PreviewService.Open').at(-1).args,['doc-set']);await page.getByRole('dialog',{name:'Previews',exact:true}).getByRole('button',{name:'Close',exact:true}).click();await page.getByRole('dialog',{name:'Previews',exact:true}).waitFor({state:'hidden'});assert(await side().getByRole('button',{name:'Browse previews',exact:true}).evaluate(e=>document.activeElement===e),'saved-set viewer restores originating sidebar focus');
 await load();await side().getByRole('button',{name:'Sessions',exact:true}).hover();await peek('Sessions').waitFor();await peek('Sessions').getByRole('button',{name:'Open session Inspect the memory layout',exact:true}).click();await page.getByText('Selected exact session',{exact:true}).waitFor();assert.deepEqual(requests.filter(r=>r.method==='SessionsService.Get').at(-1).args,['codex','recent-1']);
 await load();await side().getByRole('button',{name:'Knowledge',exact:true}).hover();await peek('Knowledge').waitFor();await peek('Knowledge').getByRole('button',{name:'Open note Keep terminal chrome minimal',exact:true}).click();await page.getByText('Selected saved memory.',{exact:true}).waitFor();assert.deepEqual(requests.filter(r=>r.method==='BrainService.Note').at(-1).args,['terminal.md']);
 await load();await side().getByRole('button',{name:'Work',exact:true}).hover();await peek('Work').waitFor();await peek('Work').getByRole('button',{name:'Open task Inspect focused task',exact:true}).click();await page.waitForFunction(()=>document.querySelector('main')?.textContent.includes('Inspect focused task'));assert.deepEqual(requests.filter(r=>r.method==='TaskService.Diff').at(-1).args,['task-one']);
 showFailedWork=true;waiting[0].exact=false;await load();await side().locator('.sidebar-needs').hover();await peek('Needs you').waitFor();assert.match(await peek('Needs you').innerText(),/May need permission/);assert.match(await peek('Needs you').innerText(),/Idle · Turn ended, verification unknown/);assert.match(await peek('Needs you').innerText(),/Recorded work failure/);await page.screenshot({path:output+'/interactive-needs-you.png'});
 await peek('Needs you').getByRole('button',{name:'Open Recorded check failure',exact:true}).click();await page.getByRole('complementary',{name:'The selected work',exact:true}).getByText('Verification exited 1',{exact:true}).waitFor();assert(!requests.some(r=>r.method==='SessionsService.Get'&&r.args[1]==='board:failed-record'),'failed work opens its board record, never a fake session');
 unlinked=true;await load();await terminalTrigger().hover();await peek('Terminals').waitFor();
 await peek('Terminals').getByText('Unlinked Codex physical pane output',{exact:true}).waitFor();
 await peek('Terminals').getByRole('button',{name:'Open terminal preview for Codex terminal %10',exact:true}).click();
 assert.deepEqual(requests.filter(r=>r.method==='SessionsService.JumpUnlinkedTerminal').at(-1).args,['physical-codex'],'unlinked terminal preview opens its exact physical target');unlinked=false;
 showFailedWork=false;waiting[0].exact=true;interactive=false;terminalCase='';
 providerScenario='';mode='rail';scale=1.6;await page.setViewportSize({width:390,height:844});await load();const rail=page.locator('.rail .ra').first();await rail.focus();await tooltip().waitFor();await assertFits();await page.screenshot({path:output+'/rail-narrow160.png'});await page.keyboard.press('Escape');
 // Touch enters the full details immediately, with no hover-only step.
 await rail.tap();await page.getByRole('dialog',{name:'Claude usage',exact:true}).waitFor();assert.equal(await tooltip().count(),0);await page.keyboard.press('Escape');
 const railNeeds=page.locator('.rail .needs .trigger');await railNeeds.focus();await peek('Needs you').waitFor();await assertFits();await page.keyboard.press('Tab');assert(await peek('Needs you').getByRole('button',{name:'Open Review sidebar permission request',exact:true}).evaluate(e=>document.activeElement===e));await page.keyboard.press('Escape');assert(await railNeeds.evaluate(e=>document.activeElement===e));await page.keyboard.press('Enter');await page.getByRole('menu').waitFor();assert.equal(await page.getByRole('menuitem').count(),2,'rail click menu remains available');await page.keyboard.press('Escape');
 mode='autohide';scale=1;await page.setViewportSize({width:1440,height:1000});await load();await openOverlay();await provider().hover();await tooltip().waitFor();await tooltip().hover();await page.waitForTimeout(600);assert(await side().isVisible(),'hoverable preview keeps expanded sidebar open');await page.screenshot({path:output+'/autohide.png'});await page.keyboard.press('Escape');await tooltip().waitFor({state:'hidden'});assert(await side().isVisible(),'first Escape dismisses only preview');
 await side().getByRole('button',{name:'Overview',exact:true}).focus();await terminalTrigger().focus();await peek('Terminals').waitFor();await page.keyboard.press('Tab');await page.mouse.move(1000,900);await page.waitForTimeout(600);assert(await side().isVisible()&&await peek('Terminals').isVisible(),'keyboard focus in interactive preview keeps auto-hide open');
 await page.keyboard.press('Shift+Tab');await peek('Terminals').waitFor({state:'hidden'});assert(await terminalTrigger().evaluate(e=>document.activeElement===e),'Shift Tab exits to trigger');
 await side().getByRole('button',{name:'Overview',exact:true}).focus();await terminalTrigger().focus();await peek('Terminals').waitFor();await peek('Terminals').getByRole('button',{name:'Open Terminals',exact:true}).focus();await page.keyboard.press('Tab');await peek('Terminals').waitFor({state:'hidden'});assert(await side().getByRole('button',{name:'Browse previews',exact:true}).evaluate(e=>document.activeElement===e),'Tab exits after the last preview control to the next sidebar item');
 await peek('Previews').waitFor();await page.keyboard.press('Escape');await page.keyboard.press('Escape');await side().waitFor({state:'hidden'});
 assert.deepEqual(errors,[]);assert(!calls.some(m=>/\.(Start|Merge|Assign|Create|Discard|Send|OpenPane)$/.test(m)));console.log('PASS interactive navigation and Needs you previews, exact terminal/task/session/note/set targets, visible errors/retry, Tab/Escape focus, provider quota states, narrow160 rail and auto-hide. '+output);
}catch(e){await page.screenshot({path:output+'/failure.png',fullPage:true});await fs.writeFile(output+'/failure.txt',(await page.locator('body').innerText())+'\n'+JSON.stringify(errors));throw e;}finally{releaseInbox?.();await browser.close();await new Promise(resolve=>server.close(resolve));}
