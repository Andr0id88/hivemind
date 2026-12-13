// Build first. Serves only this worktree's dist; all RPCs are fixtures.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const dist = path.resolve(fileURLToPath(new URL('../dist/',import.meta.url)));
const output = process.env.HEALTH_REVIEW_DIR || '/tmp/hivemind-install-health';
await fs.mkdir(output,{recursive:true});
const server = http.createServer(async (req,res) => {
  const file=path.resolve(dist, '.'+(req.url==='/'?'/index.html':req.url.split('?')[0]));
  if (!file.startsWith(dist+path.sep)) { res.writeHead(403).end(); return; }
  try { res.setHeader('Content-Type',file.endsWith('.js')?'text/javascript':file.endsWith('.css')?'text/css':file.endsWith('.png')?'image/png':'text/html'); res.end(await fs.readFile(file)); }
  catch { res.writeHead(404).end(); }
});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser = await chromium.launch({ executablePath:process.env.BROWSER_BIN||undefined,headless:true,args:['--no-sandbox'] });
const page = await browser.newPage({viewport:{width:1440,height:1100},reducedMotion:'reduce'});
const errors=[], calls=[], settingWrites=[];
page.on('pageerror',e=>errors.push(e.message));
let scale=1, fail=false, gate=null, release=null, startup="settings";
const now=new Date().toISOString();
const report={checkedAt:now,initialSetup:false,lastScan:now,items:[
  {id:'agent-claude',label:'Claude binary',status:'ok',detail:'Found on PATH.',path:'/fixture/local/bin/claude',action:'Ready to use.'},
  {id:'files-claude',label:'Claude transcripts',status:'warn',detail:'2 malformed lines were skipped in the latest scan.',action:'Check the reported files before relying on session totals.'},
  {id:'agent-copilot',label:'Copilot binary',status:'missing',detail:'Not found on PATH.',action:'Install Copilot and restart Hivemind so it inherits the updated PATH.'},
  {id:'files-codex',label:'Codex transcripts',status:'unknown',detail:'No transcript scan has completed yet.',action:'Wait for the first background scan, then refresh these checks.'},
  {id:'tap',label:'Statusline tap',status:'missing',detail:'The tap is off.',action:'Run hive tap enable when you want the statusline tap.'},
  {id:'vault',label:'Knowledge vault',status:'error',detail:'The configured vault directory cannot be read.',path:'/fixture/a-very-long-unbroken-directory-name-that-must-wrap-at-large-text-sizes/vault',action:'Check the vault path and directory permissions.'},
  {id:'cache',label:'Session cache',status:'ok',detail:'Schema 9 matches expected schema 9. 12 files indexed.',updatedAt:now,path:'/fixture/cache/hivemind/cache.db',action:'No action needed.'},
  {id:'config',label:'Configuration',status:'warn',detail:'ui.scale: expected a value from 0.8 to 1.6.',action:'Edit the reported config.toml value and refresh.'},
]};
await page.route('**/wails/custom.js',route=>route.fulfill({status:200,contentType:'text/javascript',body:''}));
await page.route('**/wails/runtime',async route=>{
  const body=route.request().postDataJSON();
  const method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.','');
  calls.push(method);let result=null;
  switch(method){
    case 'SettingsService.All':result={values:Object.fromEntries(Object.entries({'startup.view':startup,'sidebar.mode':'rail','ui.scale':scale,'ui.motion':'reduce'}).map(([k,value])=>[k,{value,source:'ui'}])),problems:[],path:'/fixture/config.toml'};break;
    case 'SettingsService.Schema':result=[];break;
    case 'PromptService.List':result={prompts:[],folders:[]};break;
    case 'SettingsService.Set':settingWrites.push(body.args.args);break;
    case 'InstallHealthService.Get':
      if(gate)await gate;
      if(fail){await route.fulfill({status:500,body:'Fixture installation read failed'});return;}
      result=report;break;
    case 'UserConfigService.Get':result={path:'/fixture/config.toml',keys:{}};break;
    case 'OverviewService.Get':case 'OverviewService.GetProject':result={generatedAt:now,agents:[],daily:[],recent:[],tapEnabled:false};break;
    case 'BoardService.Get':result={items:[],started:false,concurrency:2};break;
    case 'InboxService.Get':case 'SessionsService.Directories':case 'SessionsService.ProjectFavourites':case 'TerminalService.List':case 'TaskService.List':case 'ConflictService.Find':case 'HiveService.List':result=[];break;
    case 'RecoveryService.State':result={revision:'fixture',saved:'',ui:{project:'',active:'',tabs:[]},items:[],problem:'',decided:true,invalid:false};break;
    case 'RecoveryService.Current':result={tabs:[],ui:{project:'',active:'',tabs:[]}};break;
  }
  await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(result)});
});
const base=`http://127.0.0.1:${server.address().port}/`;
async function openHealth(){await page.goto(base);await page.getByRole('navigation',{name:'Setting groups'}).getByRole('button',{name:'Installation health',exact:true}).click();}
async function capture(name){
  const checks=page.getByRole('list',{name:'Installation checks'});await checks.waitFor();
  assert.equal(await checks.evaluate(el=>el.scrollWidth>el.clientWidth+1),false,`${name}: checks wrap`);
  const box=await checks.boundingBox();assert(box.x>=0&&box.x+box.width<=page.viewportSize().width+1,`${name}: checks fit viewport`);
  await checks.scrollIntoViewIfNeeded();
  await page.screenshot({path:`${output}/${name}.png`,fullPage:true});
  if(name==='health-large'){await page.locator('[data-check="vault"]').scrollIntoViewIfNeeded();await page.screenshot({path:`${output}/${name}-details.png`,fullPage:true});}
}
try{
  fail=true;await openHealth();await page.getByRole('alert').filter({hasText:'Retry to read installation health'}).waitFor();
  assert.equal(await page.getByRole('list',{name:'Installation checks'}).count(),0,'failed read is not empty/successful checks');
  fail=false;gate=new Promise(resolve=>release=resolve);await page.getByRole('button',{name:'Refresh checks'}).focus();await page.keyboard.press('Enter');
  await page.getByRole('button',{name:'Checking…',exact:true}).waitFor();await page.getByRole('status').filter({hasText:'Reading installation health'}).waitFor();
  release();gate=null;await capture('health-desktop');
  for(const item of report.items)assert.match(await page.locator(`[data-check="${item.id}"]`).innerText(),new RegExp(item.action.replace(/[.*+?^${}()|[\]\\]/g,'\\$&')));
  fail=true;await page.getByRole('button',{name:'Refresh checks'}).click();await page.getByRole('alert').filter({hasText:'Showing the last successful checks'}).waitFor();
  assert.equal(await page.getByRole('listitem').count(),8,'last successful checks remain visible');
  fail=false;await page.getByRole('button',{name:'Refresh checks'}).click();await page.getByRole('alert').waitFor({state:'detached'});
  for(const [name,width,s] of [['health-narrow',390,1],['health-large',390,1.6]]){scale=s;await page.setViewportSize({width,height:844});await openHealth();await capture(name);}
  scale=1;startup='overview';report.initialSetup=true;await page.setViewportSize({width:1440,height:1100});await page.goto(base);
  await page.getByRole('button',{name:'Installation health',exact:true}).first().click();await page.getByRole('heading',{name:'Installation health',exact:true}).waitFor();
  await page.keyboard.press('Control+k');await page.getByRole('dialog').getByRole('textbox').fill('Health of this install');await page.keyboard.press('Enter');await page.getByRole('heading',{name:'Installation health',exact:true}).waitFor();
  assert.deepEqual(errors,[]);
  const writes=calls.filter(m=>m!=='SettingsService.Set'&&/Set$|Save|Build|Probe|Enable|Launch|Open$|Refresh$/.test(m));assert.deepEqual(writes,[],'health performs no mutating or agent probe calls');
  assert(settingWrites.every(args=>args?.[0]==='startup.last'),'only existing navigation persistence may write settings');
  console.log('Installation health browser checks passed');
}finally{await browser.close();server.close();}
