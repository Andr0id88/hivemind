// Actual rendered weekly budgets with synthetic RPCs. No backend,
// agents, transcript files or user settings are accessed.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const dist=path.resolve(fileURLToPath(new URL('../dist/',import.meta.url)));
const output=process.env.BUDGET_REVIEW_DIR||'/tmp/hivemind-budgets';await fs.mkdir(output,{recursive:true});
const server=http.createServer(async(req,res)=>{const file=path.resolve(dist,'.'+(req.url==='/'?'/index.html':req.url.split('?')[0]));if(!file.startsWith(dist+path.sep)){res.writeHead(403).end();return;}try{res.setHeader('Content-Type',file.endsWith('.js')?'text/javascript':file.endsWith('.css')?'text/css':'text/html');res.end(await fs.readFile(file));}catch{res.writeHead(404).end();}});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||undefined,headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1440,height:1000},reducedMotion:'reduce'}), errors=[],calls=[];
page.on('pageerror',e=>errors.push(e.message));
const now = new Date().toISOString();
const from='2026-11-02T00:00:00Z',to='2026-11-09T00:00:00Z';
let fail=false,empty=false;
const rows=[
 {project:'/fixture/app',unit:'tokens',limit:1000000,used:700000,usedPct:70,elapsedPct:35,unpricedCalls:0,reached:false,warning:true,forecast:{Enough:true,Exhausts:'2026-11-07T12:00:00Z',BeforeReset:true}},
 {project:'/fixture/library',unit:'usd',limit:25,used:10,usedPct:40,elapsedPct:35,unpricedCalls:2,reached:false,warning:false,forecast:{Enough:false}},
 {project:'/fixture/quiet',unit:'tokens',limit:500000,used:0,usedPct:0,elapsedPct:35,unpricedCalls:0,reached:false,warning:false,forecast:{Enough:false}},
];
await page.route('**/wails/custom.js',route=>route.fulfill({status:200,contentType:'text/javascript',body:''}));
let hidden=false;
await page.route('**/wails/runtime',async route=>{
 const body=route.request().postDataJSON(),method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.',''),args=body.args?.args||[];calls.push({method,args});let result=null;
 switch(method){
 case 'SettingsService.Set':if(args[0]==='sidebar.hidden')hidden=args[1];break;
 case 'SettingsService.All':result={values:Object.fromEntries(Object.entries({'startup.view':'overview','sidebar.mode':'pinned','sidebar.width':230,'sidebar.hidden':hidden,'ui.scale':1,'ui.motion':'reduce','terminal.background':'none'}).map(([k,value])=>[k,{value,source:'ui'}])),problems:[],path:'/fixture/config'};break;
 case 'AnalyticsService.Budgets':if(fail){await route.fulfill({status:500,body:'Fixture invalid budget configuration'});return;}result={from,to,repositories:empty?[]:rows,priceAsOf:'2026-09-25'};break;
 case 'AnalyticsService.Report':case 'AnalyticsService.ReportProject':result={byAgent:[],byProject:[],byModel:[],topCalls:[],total:{calls:0},priceAsOf:'2026-09-25'};break;
 case 'AnalyticsService.Waste':case 'AnalyticsService.WasteProject':result=[];break;
 case 'SettingsService.Schema':case 'SessionsService.ProjectFavourites':case 'TerminalService.List':case 'InboxService.Get':case 'ConflictService.Find':case 'TaskService.List':case 'HiveService.List':case 'BrainService.Search':result=[];break;
 case 'UserConfigService.Get':result={path:'/fixture/config',keys:{}};break;
 case 'OverviewService.Get':case 'OverviewService.GetProject':result={agents:[],recent:[],daily:[],generatedAt:now};break;
 case 'BoardService.Get':result={items:[],paused:true};break;
 case 'RecoveryService.State':result={revision:'fixture',items:[],decided:true,invalid:false,problem:'',ui:{tabs:[]}};break;
 case 'RecoveryService.Current':result={tabs:[],ui:{tabs:[]}};break;
 case 'SessionsService.List':case 'SessionsService.ListProject':case 'SessionsService.Directories':result=[];break;
 case 'InstallHealthService.Get':result={initialSetup:false};break;
 }
 await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(result)});
});
try {
 await page.goto(`http://127.0.0.1:${server.address().port}/`);
 const warning=page.getByRole('region',{name:'Weekly budget warnings',exact:true});await warning.waitFor();
 assert.equal(await warning.locator('li').count(),1);await warning.getByText('app',{exact:true}).waitFor();
 const view=warning.getByRole('button',{name:'View budgets',exact:true});await view.focus();await page.keyboard.press('Enter');
 const budgets=page.getByRole('region',{name:'Weekly repository budgets',exact:true});await budgets.waitFor();
 assert.equal(await budgets.locator('li').count(),3);
 await budgets.getByText(/2 calls cannot be priced/).waitFor();await budgets.getByText('quiet',{exact:true}).waitFor();
 assert.equal(await budgets.getByText('Not enough history for a pace forecast',{exact:true}).count(),2);
 await page.screenshot({path:`${output}/budgets-desktop.png`,fullPage:true});
 await page.getByRole('button',{name:'30 days',exact:true}).click();assert.equal(await budgets.locator('li').count(),3);
 await page.setViewportSize({width:600,height:1000});
 await page.keyboard.press('Control+Shift+B');
 await page.getByRole('complementary',{name:'Sidebar',exact:true}).waitFor({state:'hidden'});
 await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));
 assert.equal(await page.evaluate(()=>getComputedStyle(document.documentElement).getPropertyValue('--ui-scale')),'1.6');
 await budgets.evaluate(el=>el.scrollIntoView({block:'start'}));
 assert.equal(await budgets.evaluate(el=>el.scrollWidth>el.clientWidth+1),false);
 assert((await budgets.boundingBox()).width > 450);
 await page.screenshot({path:`${output}/budgets-narrow.png`,fullPage:true});
 await page.keyboard.press('g');await page.keyboard.press('o');await warning.waitFor();
 fail=true;await warning.getByRole('button',{name:'View budgets',exact:true}).click();await page.getByText(/Could not read weekly budgets: Fixture invalid/).waitFor();
 fail=false;const retry=page.getByRole('button',{name:'Retry budgets',exact:true});await retry.focus();await page.keyboard.press('Enter');await budgets.waitFor();
 empty=true;await page.keyboard.press('g');await page.keyboard.press('o');await page.getByRole('heading',{name:'Overview',exact:true}).waitFor();
 await page.waitForTimeout(100);assert.equal(await warning.count(),0);
 assert.deepEqual(errors,[]);console.log('PASS: overview overshoot, keyboard navigation, read-only budgets, unpriced costs, empty history, unchanged period, errors/retry, no-budget state and narrow160%. '+output);
} finally {await browser.close();await new Promise(resolve=>server.close(resolve));}
