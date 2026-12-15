import {selectOption, selectValue} from './select-driver.mjs';
// Fixture-only UI acceptance test. Run after npm run build, with Playwright
// available (or PLAYWRIGHT_MODULE pointing at its index.mjs). No backend or
// connected agent is launched; all RPC calls use the in-memory fixtures below.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const dist = fileURLToPath(new URL('../dist/', import.meta.url));
const server = http.createServer(async (req, res) => {
  const file = path.join(dist, req.url === '/' ? 'index.html' : req.url.split('?')[0]);
  if (!file.startsWith(dist)) { res.writeHead(403).end(); return; }
  try {
    res.setHeader('Content-Type', file.endsWith('.js') ? 'text/javascript' : file.endsWith('.css') ? 'text/css' : file.endsWith('.png') ? 'image/png' : 'text/html');
    res.end(await fs.readFile(file));
  } catch { res.writeHead(404).end(); }
});
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
const browser = await chromium.launch({ executablePath: process.env.BROWSER_BIN || undefined, headless: true, args: ['--no-sandbox'] });
const page = await browser.newPage({ viewport: { width: 1440, height: 1000 }, reducedMotion: 'reduce' });
page.setDefaultTimeout(5000);
await page.addInitScript(()=>{window.fixtureReveals=0;const animate=Element.prototype.animate;Element.prototype.animate=function(frames,options){if(options?.duration===140)window.fixtureReveals++;return animate.call(this,frames,options);};});
const errors = []; page.on('pageerror', e => errors.push(e.message));
const issue={number:70,title:'Fixture issue',body:'Implement the fixture',url:'https://github.com/fixture/repo/issues/70',state:'open',updatedAt:new Date().toISOString(),labels:[],assignees:[]};
const repo={dir:'/fixture/project',name:'fixture/repo',branch:'main',issues:[issue],limited:false};
let links=[],liveSessions=[],linkFailure=false;
let tasks=[],calls=[],launchFailure=true,taskFailure=false,issueFailure=false,issueDelay=0,drafts=[];
await page.route('**/wails/runtime',async route=>{
 const body=route.request().postDataJSON(),method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.','');calls.push(method);let result=null;
 switch(method){
 case 'RecoveryService.State':result={revision:'fixture',saved:'',ui:{project:'',active:'',tabs:[]},items:[],problem:'',decided:true,invalid:false};break;
 case 'RecoveryService.Current':result={tabs:[],ui:{project:'',active:'',tabs:[]}};break;
 case 'SettingsService.All':result={values:{'startup.view':{value:'tasks',source:'ui'},'workspace.background':{value:'none',source:'ui'}},problems:[],path:''};break;
 case 'SettingsService.Schema':result=[];break;
 case 'UserConfigService.Get':result={path:'',keys:{}};break;
 case 'OverviewService.Get':result={generatedAt:new Date().toISOString(),agents:[],daily:[],recent:[],tapEnabled:false};break;
 case 'SessionsService.Directories':result=['/fixture/project'];break;
 case 'SessionsService.ProjectFavourites':case 'TerminalService.List':case 'ConflictService.Find':result=[];break;
 case 'InboxService.Get':result=liveSessions;break;
 case 'IssueService.SessionLinks':result=links;break;
 case 'IssueService.LinkSession':if(linkFailure){await route.fulfill({status:500,body:'Fixture association save failed'});return;}links=[{id:'link-1',issueUrl:issue.url,project:repo.dir,agent:'codex',session:'live-session',created:new Date().toISOString()}];result=links[0];break;
 case 'IssueService.UnlinkSession':links=[];break;
 case 'IssueService.Drafts':result=drafts;break;
 case 'ReviewService.ForTask':result=[{reviewer:'claude',status:'done',output:'Check empty-workspace handling.',started:new Date().toISOString()}];break;
 case 'ModelService.Reasoning':result={model:body.args.args[1],source:'Fixture reasoning cache',choices:[{effort:'medium',description:'Fixture medium effort'}],default:'medium'};break;
 case 'BoardService.Get':result={started:false,concurrency:2,items:[]};break;
 case 'TaskService.Get':result=tasks.find(t=>t.id===body.args.args[0]);break;
 case 'TaskService.List':if(taskFailure){await route.fulfill({status:500,body:'Fixture task read failed'});return;}result=tasks;break;
 case 'IssueService.WorkCounts':result={total:tasks.length,queued:0,running:tasks.filter(t=>t.state==='open'&&t.live==='working').length,input:tasks.filter(t=>t.state==='open'&&t.live==='permission').length,review:tasks.filter(t=>t.state==='open'&&['idle','ready'].includes(t.live)).length,integrated:tasks.filter(t=>t.state==='merged').length,stopped:tasks.filter(t=>t.state==='open'&&t.live==='stopped').length};break;
 case 'IssueService.List':if(issueDelay)await new Promise(r=>setTimeout(r,issueDelay));if(issueFailure){await route.fulfill({status:500,body:'Fixture GitHub read failed'});return;}result={projects:[repo],warnings:[],updated:new Date().toISOString()};break;
 case 'IssueService.Detail':result={...issue,revision:'reviewed-fixture-revision',html:'<p>Implement the fixture</p>'};break;
 case 'IssueService.ReviewPlan':{const plan=body.args?.args?.[0];result={token:'fixture-review',plan,prompt:'Implement issue #70\n\nReviewed scope: '+plan.brief.scope,issueUrl:issue.url,baseCommit:'exact-base-123',modelSource:'Provider configured default',expires:new Date(Date.now()+900000).toISOString()};break;}
 case 'IssueService.StartPlan': {const task={id:'issue-70',title:'#70 Fixture issue',prompt:'Implement issue #70',agent:'claude',repo:repo.dir,base:'main',baseCommit:'exact-base-123',branch:'task/issue-70',worktree:'/fixture/worktree',created:new Date().toISOString(),state:'open',live:'stopped',why:'No agent running',activity:'',issueUrl:issue.url};tasks=[task];result={task,item:{id:'queue-70',taskId:task.id,state:'running',launchFailed:true,issueUrl:issue.url},error:'Fixture launch unavailable'};break;}
 case 'TerminalService.OpenWorkspace':if(launchFailure){await route.fulfill({status:500,body:'Fixture launch unavailable'});return;}result={id:'fixture-terminal',title:'Workspace',dir:'/fixture/worktree'};break;
 case 'IssueService.ResumeTask':if(launchFailure){await route.fulfill({status:500,body:'Fixture launch unavailable'});return;}tasks[0]={...tasks[0],live:'permission',why:'Awaiting approval'};result=tasks[0];break;
 case 'TerminalService.Place':tasks[0]={...tasks[0],live:'permission',why:'Awaiting approval'};break;
 case 'TaskService.Checks':result={command:'make test',ready:true,reason:'Required command passed for the current task and base revisions',history:[]};break;
 case 'TaskService.Diff':if(tasks.length&&tasks.every(t=>t.state!=='open')){await route.fulfill({status:500,body:'task is merged; worktree removed'});return;}result={tip:'tip-456',commits:['tip-456 fixture change'],files:['file.go'],untracked:[],dirty:false,patch:'diff --git a/file.go b/file.go\n--- a/file.go\n+++ b/file.go\n@@ -1 +1 @@\n-old\n+new',truncated:false};break;
 case 'ReviewService.ReviewerFor':result={agent:'codex',why:'fixture'};break;
 case 'TaskService.Merge':tasks[0]={...tasks[0],state:'merged'};result={how:'fast-forward',into:'main'};break;
 }
 await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(result)});
});
const btn=name=>page.getByRole('button',{name,exact:true});
async function closeMenu(){const box=page.getByRole('dialog',{name:'Issues',exact:true});if(await box.isVisible()){await box.getByRole('button',{name:'Start or resume work',exact:true}).focus();await page.keyboard.press('Escape');}}
async function menu(){await closeMenu();await page.keyboard.press('Control+Space');await page.keyboard.press('i');await page.getByRole('dialog',{name:'Issues',exact:true}).waitFor();await page.waitForFunction(()=>document.activeElement?.getAttribute('aria-label')==='Start or resume work');}
async function menuGeometry(){return page.getByRole('dialog',{name:'Issues',exact:true}).evaluate(box=>[box,...box.querySelectorAll('.actions button')].map(el=>{const {x,y,width,height}=el.getBoundingClientRect();return {x,y,width,height};}));}
async function assertStableMenu(before){const after=await menuGeometry();for(let i=0;i<before.length;i++)for(const key of ['x','y','width','height'])assert.ok(Math.abs(after[i][key]-before[i][key])<1,`Menu element ${i} ${key} moved from ${before[i][key]} to ${after[i][key]}`);}
try{
 await page.goto(`http://127.0.0.1:${server.address().port}/`);await page.getByRole('heading',{name:'Work',exact:true}).waitFor();
 await menu();assert.equal(calls.filter(x=>/Assign|StartPlan|QueuePlan|StartQueued|ResumeTask|Merge|Create|Place/.test(x)).length,0);
 await page.getByRole('button',{name:'Find an issue',exact:true}).click();
 await page.waitForFunction(()=>document.activeElement?.getAttribute('aria-label')==='Search GitHub issues');
 await menu();await page.getByRole('button',{name:'Create an issue',exact:true}).click();
 await page.getByRole('dialog',{name:'Create GitHub issue',exact:true}).waitFor();await page.keyboard.press('Escape');
 assert.equal(calls.filter(x=>/Assign|StartPlan|QueuePlan|StartQueued|ResumeTask|Merge|Create|Place/.test(x)).length,0);
 await page.emulateMedia({reducedMotion:'no-preference'});await page.getByRole('button',{name:/fixture\/repo · #70 Fixture issue/}).click();await page.getByLabel('Issue acceptance criteria',{exact:true}).waitFor();await page.waitForTimeout(180);const reveals=await page.evaluate(()=>window.fixtureReveals);assert(reveals>0,'explicit issue open reveals details');await selectOption(page.getByLabel('Issue view',{exact:true}),'drafts');await selectOption(page.getByLabel('Issue view',{exact:true}),'all');await page.waitForTimeout(180);assert.equal(await page.evaluate(()=>window.fixtureReveals),reveals,'returning from drafts cannot replay an old reveal');await page.emulateMedia({reducedMotion:'reduce'});
 await page.getByLabel('Issue acceptance criteria',{exact:true}).fill('The fixture produces a reviewable task');await btn('Review launch').click();await btn('Start Claude Code on #70').click();await page.getByText(/Task created; the agent did not start/).waitFor();
 assert.equal(calls.filter(x=>x==='IssueService.StartPlan').length,1);
 launchFailure=false;await btn('Retry starting Claude Code').click();await page.getByText('Awaiting approval',{exact:true}).waitFor();assert.equal(calls.filter(x=>x==='IssueService.StartPlan').length,1);
 await page.getByText('exact-base-123',{exact:true}).waitFor();
 assert.equal(await btn('Start Claude Code on #70').count(),0);
 tasks[0]={...tasks[0],live:'idle',why:'Fixture turn finished'};
 await page.getByText('Fixture turn finished',{exact:true}).waitFor({timeout:12000});
 await btn('Merge into main').click();await btn('Merge').click();await page.getByText('Integrated locally. Push, PR creation and closing the GitHub issue are separate actions.',{exact:true}).waitFor();
 await page.getByRole('complementary',{name:'Issue inspector'}).getByRole('button',{name:'Rebuild & reload',exact:true}).waitFor();assert.equal(calls.filter(x=>x==='TaskService.Merge').length,1);
 await page.keyboard.press('Escape');await page.getByRole('dialog').waitFor({state:'hidden'});await menu();
 const mergedMenu=page.getByRole('dialog',{name:'Issues',exact:true});await mergedMenu.getByRole('button',{name:'Review work',exact:true}).focus();await mergedMenu.getByText('Integrated locally',{exact:true}).waitFor();
 const closedDiffReads=calls.filter(x=>x==='TaskService.Diff').length;await mergedMenu.getByText('Changes & saved reviews',{exact:true}).click();await mergedMenu.getByText('Check empty-workspace handling.',{exact:true}).waitFor();assert.equal(calls.filter(x=>x==='TaskService.Diff').length,closedDiffReads,'merged menu does not query a removed worktree');assert.equal(await mergedMenu.getByText('task is merged; worktree removed',{exact:false}).count(),0);
 await page.screenshot({path:process.env.ISSUE_MENU_INTEGRATION_SCREENSHOT||'/tmp/hivemind-merged-menu.png'});await mergedMenu.getByRole('button',{name:'View integration evidence',exact:true}).click();await page.getByRole('region',{name:'Local integration evidence'}).waitFor();await page.waitForFunction(()=>document.activeElement?.getAttribute('aria-label')==='Local integration evidence');
 await menu();await page.getByRole('button',{name:'Review work',exact:true}).click();
 await page.getByRole('heading',{name:'Evidence before integration',exact:true}).waitFor();
 for(const [width,height] of [[375,812],[812,375]]){await page.setViewportSize({width,height});await menu();assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth),true);await page.keyboard.press('Escape');await page.getByRole('dialog',{name:'Issues',exact:true}).waitFor({state:'hidden'});}

 // The context panel loads real service data without starting agents.
 tasks=[{...tasks[0],state:'open',live:'permission',why:'Waiting for a response',activity:''}];
 await page.setViewportSize({width:1440,height:1000});await menu();
 const menuBox=page.getByRole('dialog',{name:'Issues',exact:true});

 assert.equal(await menuBox.locator('[aria-current=true]').getAttribute('aria-label'),'Start or resume work','stationary pointer changed menu');
 await menuBox.getByText('Needs input',{exact:true}).waitFor();
 await page.screenshot({path:'/tmp/hivemind-issues-menu-live.png'});
 const writesBefore=calls.filter(x=>/Assign|StartPlan|QueuePlan|StartQueued|ResumeTask|Merge|Create|Place/.test(x)).length;
 await menuBox.getByRole('button',{name:'Open issue board',exact:true}).focus();await menuBox.getByRole('button',{name:/fixture\/repo · #70/}).waitFor();
 await menuBox.getByRole('button',{name:/fixture\/repo · #70/}).click();await page.getByRole('complementary',{name:'Issue inspector'}).getByRole('button',{name:'Fullscreen f',exact:true}).click();await page.getByRole('dialog',{name:'fixture/repo #70',exact:true}).waitFor();
 await page.waitForFunction(()=>document.activeElement?.closest('[role=dialog]')?.getAttribute('aria-label')==='fixture/repo #70');
 await page.evaluate(()=>document.activeElement?.blur());
 await page.keyboard.press('Escape');await menu();await menuBox.getByRole('button',{name:'Open task →',exact:true}).click();
 await page.getByRole('button',{name:'Open terminal',exact:false}).waitFor();
 tasks=[{...tasks[0],live:'stopped',why:'No agent running'}];await menu();
 await menuBox.getByText('No agent running',{exact:true}).waitFor();
 const beforeReview=await menuGeometry();
 await menuBox.getByRole('button',{name:'Review work',exact:true}).focus();
 await menuBox.getByText('Changes & saved reviews',{exact:true}).click();
 await menuBox.getByText('1 changed file · 1 commit',{exact:false}).waitFor();
 await menuBox.getByText('Check empty-workspace handling.',{exact:true}).waitFor();
 await assertStableMenu(beforeReview);
 assert.equal(calls.filter(x=>/Assign|StartPlan|QueuePlan|StartQueued|ResumeTask|Merge|Create|Place/.test(x)).length,writesBefore);
 await page.screenshot({path:'/tmp/hivemind-issues-menu-review.png'});
 await closeMenu();
 drafts=[{id:'draft-1',repository:{dir:repo.dir,name:repo.name,branch:'main'},title:'My saved draft',body:'A local idea',created:new Date().toISOString(),status:'ready'}];
 await menu();await menuBox.getByRole('button',{name:'Create an issue',exact:true}).focus();
 await menuBox.getByText('My saved draft',{exact:true}).waitFor();await menuBox.getByRole('button',{name:'Open draft →',exact:true}).click();
 await page.getByRole('dialog',{name:'Review issue draft',exact:true}).waitFor();assert.equal(await page.getByLabel('Issue title').inputValue(),'My saved draft');await page.keyboard.press('Escape');
 // Read failures stay visible and can be retried; they are not empty states.
 taskFailure=true;await menu();await menuBox.getByText('Fixture task read failed',{exact:false}).waitFor();assert.equal(await menuBox.getByText('No active issue tasks here.',{exact:false}).count(),0);
 taskFailure=false;await menuBox.getByRole('button',{name:'Refresh',exact:true}).click();await menuBox.getByText('No agent running',{exact:true}).waitFor();
 issueFailure=true;await menuBox.getByRole('button',{name:'Find an issue',exact:true}).focus();await menuBox.getByText('Fixture GitHub read failed',{exact:false}).waitFor();
 issueFailure=false;await menuBox.getByRole('button',{name:'Refresh',exact:true}).click();await menuBox.getByRole('button',{name:/fixture\/repo · #70/}).waitFor();await page.keyboard.press('Escape');
 // A slow request after closing cannot overwrite a new menu visit.
 issueDelay=350;await menu();await menuBox.getByRole('button',{name:'Open issue board',exact:true}).focus();await page.keyboard.press('Escape');await menu();await page.waitForTimeout(450);await menuBox.getByRole('heading',{name:'Continue issue work',exact:true}).waitFor();issueDelay=0;
 // Keyboard focus previews; mnemonic activates. Tab can reach side actions.
 await menuBox.getByRole('button',{name:'Start or resume work',exact:true}).focus();await page.keyboard.press('ArrowDown');await menuBox.getByRole('heading',{name:'Recent issues',exact:true}).waitFor();
 await page.keyboard.press('n');await page.getByRole('dialog',{name:'Create GitHub issue',exact:true}).waitFor();await page.keyboard.press('Escape');
 // A stationary pointer must keep its selection through loading and content changes.
 // Several cards exceed the preview height, including at larger UI scales.
 tasks=Array.from({length:4},(_,i)=>({...tasks[0],id:`task-${i}`,title:`#${70+i} Fixture work with a longer title to wrap onto another line`}));
 repo.issues=Array.from({length:4},(_,i)=>({...issue,number:70+i,url:`https://github.com/fixture/repo/issues/${70+i}`,body:'A longer issue description. '.repeat(20)}));
 drafts=Array.from({length:4},(_,i)=>({...drafts[0],id:`draft-${i}`,body:'A longer saved draft description. '.repeat(20)}));
 const selections=[['Open issue board','Recent issues'],['Find an issue','Find an issue'],['Create an issue','Your local drafts'],['Review work','Work to inspect'],['Start or resume work','Continue issue work']];
 for(const scale of ['1','1.25']){
  await page.evaluate(scale=>document.documentElement.style.setProperty('--ui-scale',scale),scale);
  issueDelay=350;await menu();await menuBox.locator('.preview-card').nth(3).waitFor();
  const geometry=await menuGeometry();
  for(const [action,heading] of selections){
   const rect=await menuBox.getByRole('button',{name:action,exact:true}).boundingBox();
   await page.mouse.move(rect.x+rect.width/2,rect.y+3);
   await menuBox.getByRole('heading',{name:heading,exact:true}).waitFor();
   await assertStableMenu(geometry);
   await page.waitForTimeout(450);
   await menuBox.getByRole('heading',{name:heading,exact:true}).waitFor();
   await assertStableMenu(geometry);
  }
  const preview=menuBox.getByRole('region',{name:'Issue preview'});
  assert.equal(await preview.evaluate(el=>el.scrollHeight>el.clientHeight),true);
  await preview.hover();await page.mouse.wheel(0,1000);
  await page.waitForFunction(()=>document.querySelector('#issue-menu-preview')?.scrollTop>0);
  await assertStableMenu(geometry);
  await page.keyboard.press('Escape');issueDelay=0;
 }
 await page.evaluate(()=>document.documentElement.style.removeProperty('--ui-scale'));
 await page.setViewportSize({width:375,height:812});await menu();assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth),true);await page.screenshot({path:'/tmp/hivemind-issues-menu-mobile.png'});await page.keyboard.press('Escape');
 // Stacked layouts keep every action and the end of a long preview reachable.
 for(const [width,height] of [[375,812],[812,375]]){
  await page.setViewportSize({width,height});await menu();
  await menuBox.getByRole('button',{name:'Review work',exact:true}).focus();
  const lastTask=menuBox.getByRole('button',{name:'Inspect task →',exact:true}).last();
  await lastTask.waitFor();await lastTask.focus();
  const taskRect=await lastTask.boundingBox(),footerRect=await menuBox.locator('footer').boundingBox(),dialogRect=await menuBox.boundingBox();
  assert.ok(taskRect.y>=dialogRect.y && taskRect.y+taskRect.height<=footerRect.y);
  assert.ok(dialogRect.y>=0 && dialogRect.y+dialogRect.height<=height);
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth),true);
  await page.keyboard.press('Escape');
 }
 // The real workflow supports hjkl regions, editable search, saved views and local associations.
 await closeMenu();await page.setViewportSize({width:1440,height:1000});
 liveSessions=[{agent:'codex',session:'live-session',project:repo.dir,title:'Existing Codex conversation',pid:42,state:'permission',exact:false,why:'May be waiting for a response',since:new Date().toISOString()}];
 await page.reload();await page.getByRole('heading',{name:'Work',exact:true}).waitFor();await menu();
 await page.keyboard.press('j');await menuBox.getByRole('heading',{name:'Recent issues',exact:true}).waitFor();
 await page.keyboard.press('l');assert.equal(await page.evaluate(()=>document.getElementById('issue-menu-preview').contains(document.activeElement)),true);
 await page.keyboard.press('h');assert.equal(await page.evaluate(()=>document.activeElement?.getAttribute('aria-label')),'Open issue board');
 // Hold the slash focus timer so Escape happens before it, as under rendering load.
 await page.clock.pauseAt(new Date());
 await page.keyboard.press('/');await page.getByLabel('Find in issue preview').fill('hjkl');assert.equal(await page.getByLabel('Find in issue preview').inputValue(),'hjkl');
 await page.keyboard.press('Escape');assert.equal(await menuBox.isVisible(),true);assert.equal(await page.evaluate(()=>document.activeElement?.getAttribute('aria-label')),'Find an issue');
 await page.clock.runFor(1);assert.equal(await page.evaluate(()=>document.activeElement?.getAttribute('aria-label')),'Find an issue','delayed slash focus cannot undo Escape');await page.clock.resume();await page.keyboard.press('b');
 const issueList=page.getByLabel('Issues',{exact:true}), inspector=page.getByRole('complementary',{name:'Issue inspector'});
 await issueList.locator('.issue').first().focus();
 await page.keyboard.press('j');assert.equal(await issueList.locator('[aria-current="true"]').count(),1);
 await page.keyboard.press('k');await page.keyboard.press('l');assert.equal(await inspector.evaluate(el=>el.contains(document.activeElement)),true);
 await page.keyboard.press('h');assert.equal(await issueList.evaluate(el=>el.contains(document.activeElement)),true);
 await page.keyboard.press('/');await page.getByLabel('Search GitHub issues').fill('hjkl');assert.equal(await page.getByLabel('Search GitHub issues').inputValue(),'hjkl');await page.keyboard.press('Escape');
 await page.getByLabel('Search GitHub issues').fill('');
 await inspector.getByRole('button',{name:/^Local work/}).click();
 const launchesBefore=calls.filter(x=>x==='TerminalService.Place'||x==='IssueService.ResumeTask').length;
 await selectOption(page.getByLabel('Running session in this checkout'), JSON.stringify(['codex','live-session']));
 linkFailure=true;await btn('Link existing session').click();await page.getByText('Fixture association save failed',{exact:false}).waitFor();assert.equal(links.length,0);
 linkFailure=false;await btn('Link existing session').click();await page.getByRole('region',{name:'Linked sessions'}).getByRole('button',{name:'Unlink',exact:true}).waitFor();
 assert.equal(links.length,1);assert.equal(calls.filter(x=>x==='TerminalService.Place'||x==='IssueService.ResumeTask').length,launchesBefore);
 await btn('Unlink').click();await page.getByText('No sessions linked yet.',{exact:true}).waitFor();assert.equal(links.length,0);
 await inspector.getByRole('button',{name:'Checks',exact:true}).click();await page.getByText('Required command passed for the current task and base revisions',{exact:true}).waitFor();
 await inspector.getByRole('button',{name:/^Reviews/}).click();await page.getByText('Check empty-workspace handling.',{exact:true}).waitFor();
 await page.screenshot({path:'/tmp/hivemind-issue-workflow/implemented-review.png'});
 await btn('Board').click();await selectOption(page.getByLabel('Issue view',{exact:true}), 'inspect');
 await page.getByText('View options',{exact:true}).click();await page.getByLabel('Inspector width',{exact:true}).fill('60');
 await page.waitForFunction(()=>Object.keys(localStorage).some(k=>k.startsWith('hivemind.issues.view.v1:')&&JSON.parse(localStorage[k]).width===60));
 await page.reload();await page.getByRole('heading',{name:'Work',exact:true}).waitFor();await menu();await page.keyboard.press('b');
 assert.equal(await selectValue(page.getByLabel('Issue view',{exact:true})),'inspect');assert.equal(await page.locator('.issue-workspace.columns').count(),1);
 await page.getByText('View options',{exact:true}).click();assert.equal(await page.getByLabel('Inspector width',{exact:true}).inputValue(),'60');
 await btn('Reset saved view').click();assert.equal(await selectValue(page.getByLabel('Issue view',{exact:true})),'all');
 await page.getByText('View options',{exact:true}).click();await issueList.locator('.issue').first().click();
 await page.screenshot({path:'/tmp/hivemind-issue-workflow/implemented-issues.png'});
 await menu();await btn('Needs me →').click();await page.getByRole('region',{name:'Work attention',exact:true}).waitFor();await page.getByRole('region',{name:'Work attention',exact:true}).getByText(/May need input/).waitFor();
 await page.screenshot({path:'/tmp/hivemind-issue-workflow/implemented-attention.png'});
 // Missing terminal panes never silently start a new agent.
 tasks=tasks.map(t=>({...t,live:'permission'}));await menu();await menuBox.getByRole('button',{name:'Open terminal →',exact:true}).first().click();await menuBox.getByText(/No existing agent pane found/).waitFor();
 assert.equal(calls.filter(x=>x==='TerminalService.Place'||x==='IssueService.ResumeTask').length,launchesBefore);await closeMenu();
 assert.deepEqual(errors,[]);console.log('Issues workflow fixture passed: issue launch/retry/merge, deep links, read errors, stable geometry, hjkl focus and typing, saved views/reset, association errors/link/unlink without launch, review evidence, attention queue and missing-pane protection.');
}catch(e){console.error('Page errors:',errors);console.error('Focus:',await page.evaluate(()=>document.activeElement?.outerHTML.slice(0,600)));console.error(await page.locator('body').innerText());throw e;}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
