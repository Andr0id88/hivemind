// Build first. Serves only this worktree's dist; all RPCs are fixtures.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const dist = path.resolve(fileURLToPath(new URL('../dist/',import.meta.url)));
const output = process.env.DEVELOPMENT_REVIEW_DIR || '/tmp/hivemind-development';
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
page.setDefaultTimeout(10000);
const errors=[],calls=[];page.on('pageerror',e=>errors.push(e.message));
let scale=1,failRead=false,moved=false,phase='',canRestart=false;
let saved='',detected='/fixture/repo/hivemind',executable='/fixture/local/bin/hivemind';
const choice='/fixture/worktrees/ønsket kilde/hivemind';
const now=new Date().toISOString();
function source(){return {saved,detected,resolved:saved?(moved?'':saved):detected,executable,problem:moved?'Saved source is unavailable or invalid. Choose a valid checkout in Development settings or explicitly use automatic source.':''};}
await page.route('**/wails/custom.js',route=>route.fulfill({status:200,contentType:'text/javascript',body:''}));
await page.route('**/wails/runtime',async route=>{
  const body=route.request().postDataJSON();const method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.','');const args=body.args?.args||[];
  calls.push({method,args});let result=null;
  async function fail(message){await route.fulfill({status:500,body:message});}
  switch(method){
    case 'SettingsService.All':result={values:Object.fromEntries(Object.entries({'startup.view':'settings','sidebar.mode':'rail','ui.scale':scale,'ui.motion':'reduce'}).map(([k,value])=>[k,{value,source:'ui'}])),problems:[],path:'/fixture/config.toml'};break;
    case 'SettingsService.Schema':result=[];break;
    case 'DeveloperService.Source':if(failRead){await fail('Source settings cannot be read');return;}result=source();break;
    case 'DeveloperService.ValidateSource':case 'DeveloperService.SaveSource':
      if(args[0]!==choice){await fail('Choose a Hivemind source checkout containing go.mod');return;}
      if(method.endsWith('SaveSource')){saved=args[0];moved=false;phase='';result=source();}else result=args[0];break;
    case 'DeveloperService.ResetSource':saved='';moved=false;phase='';result=source();break;
    case 'DeveloperService.Status':result={directory:source().resolved,executable,sourceError:source().problem,phase,log:phase?'Fixture compiler output':'',error:phase==='failed'?'Compiler returned exit status 2':'',canRestart};break;
    case 'DeveloperService.Build':phase='building';break;
    case 'DeveloperService.Cancel':phase='cancelled';break;
    case 'DeveloperService.Restart':throw new Error('Fixture must never restart');
    case 'PromptService.List':result={prompts:[],exists:true,dir:'/fixture/prompts'};break;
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
const buildCalls=()=>calls.filter(c=>c.method==='DeveloperService.Build');
const button=name=>page.getByRole('button',{name,exact:true});
async function open(){await page.goto(base);await page.getByRole('navigation',{name:'Setting groups'}).getByRole('button',{name:'About & updates',exact:true}).click();}
async function rebuild(moveAfterOpening=false){
 await page.getByRole('button',{name:/Build and updates$/}).click();
 const action=page.getByRole('dialog',{name:'Build & updates'}).getByRole('button',{name:'Rebuild & reload',exact:true});
 await action.focus();
 // Simulate losing the checkout between displaying the source and starting the build.
 if(moveAfterOpening)moved=true;
 await page.keyboard.press('Enter');await page.getByRole('dialog',{name:'Rebuild & reload'}).waitFor();}
async function capture(name,locator=page.locator('.development')){
 await locator.scrollIntoViewIfNeeded();const box=await locator.boundingBox();assert(box.x>=0&&box.x+box.width<=page.viewportSize().width+1,`${name}: fits viewport`);
 await page.screenshot({path:`${output}/${name}.png`,fullPage:true});
 const overflow=await locator.evaluate(el=>el.scrollWidth>el.clientWidth+1);
 if(overflow)console.log(await locator.locator('*').evaluateAll(els=>els.filter(el=>el.scrollWidth>el.clientWidth+1).map(el=>[el.tagName,el.className,el.clientWidth,el.scrollWidth])));
 assert.equal(overflow,false,`${name}: no horizontal overflow`);
 await page.screenshot({path:`${output}/${name}.png`,fullPage:true});
 if(name==='development-large'){await locator.locator('.actions').scrollIntoViewIfNeeded();await page.screenshot({path:`${output}/${name}-actions.png`,fullPage:true});}
}
try{
 failRead=true;await open();await page.getByRole('alert').filter({hasText:'Source settings cannot be read'}).waitFor();
 failRead=false;await button('Retry source settings').click();await page.getByLabel('Source-folder override').waitFor();
 assert.equal(await page.getByLabel('Source-folder override').inputValue(),'','automatic discovery is not a saved override');assert.equal(buildCalls().length,0);
 await capture('development-desktop');
 await page.getByLabel('Source-folder override').fill('/fixture/not-a-checkout');await button('Validate folder').click();await page.getByRole('alert').filter({hasText:'Choose a Hivemind source checkout'}).waitFor();assert.equal(saved,'');
 await page.getByLabel('Source-folder override').fill(choice);await button('Validate folder').focus();await page.keyboard.press('Enter');await page.getByRole('status').filter({hasText:'has not been saved or built'}).waitFor();assert.equal(saved,'');
 await button('Save source').click();await page.getByRole('status').filter({hasText:'Source saved'}).waitFor();assert.equal(saved,choice);assert.equal(buildCalls().length,0,'saving never builds');
 await open();assert.equal(await page.getByLabel('Source-folder override').inputValue(),choice,'override persists across reopening');
 await rebuild();await page.getByRole('heading',{name:'Building your changes'}).waitFor();assert.deepEqual(buildCalls().at(-1).args,[choice]);
 assert.equal(await page.getByRole('dialog',{name:'Rebuild & reload'}).locator('input').count(),0,'build requires no path confirmation');
 phase='failed';await page.getByRole('heading',{name:'Build failed',exact:true}).waitFor();assert.equal(calls.some(c=>c.method==='DeveloperService.Restart'),false);
 await button('Close build and updates').click();
 await rebuild(true);await button('Open Development settings').waitFor();const count=buildCalls().length;assert.equal(count,1,'moved override blocks automatic fallback');
 await page.setViewportSize({width:390,height:844});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));await capture('rebuild-source-error-large',page.getByRole('dialog',{name:'Rebuild & reload'}));
 await button('Open Development settings').focus();await page.screenshot({path:`${output}/rebuild-recovery-large.png`,fullPage:true});await page.keyboard.press('Enter');await page.getByRole('dialog',{name:'Rebuild & reload'}).waitFor({state:'detached'});await page.getByText('Saved source is unavailable or invalid.',{exact:false}).waitFor();
 await button('Use automatic source').focus();await page.keyboard.press('Enter');await page.getByRole('status').filter({hasText:'Automatic source selected'}).waitFor();await page.waitForFunction(()=>document.activeElement?.id==='development-source');assert.equal(saved,'');assert.equal(buildCalls().length,count,'reset never builds');
 for(const [name,width,s] of [['development-narrow',390,1],['development-large',390,1.6]]){scale=s;await page.setViewportSize({width,height:844});await open();await capture(name);}
 scale=1;await page.setViewportSize({width:1440,height:1100});await open();await rebuild();await page.getByRole('heading',{name:'Building your changes'}).waitFor();assert.deepEqual(buildCalls().at(-1).args,[detected]);
 phase='ready';await page.getByRole('heading',{name:'Build complete',exact:true}).waitFor();await page.getByText('Restart the server from its launcher to use the new version.',{exact:true}).waitFor();assert.equal(await button('Reload now').count(),0,'browser build does not offer desktop restart');
 await page.getByRole('dialog',{name:'Rebuild & reload'}).getByText(executable,{exact:true}).waitFor();
 assert.deepEqual(errors,[]);console.log('Development settings and source recovery browser checks passed');
}finally{await browser.close();server.close();}
