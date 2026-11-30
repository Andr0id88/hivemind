// Actual rendered search/session components with synthetic RPCs. No backend,
// agents, transcript files or user settings are accessed.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const dist=path.resolve(fileURLToPath(new URL('../dist/',import.meta.url)));
const output=process.env.EDITOR_REVIEW_DIR||'/tmp/hivemind-editor-names';await fs.mkdir(output,{recursive:true});
const server=http.createServer(async(req,res)=>{const file=path.resolve(dist,'.'+(req.url==='/'?'/index.html':req.url.split('?')[0]));if(!file.startsWith(dist+path.sep)){res.writeHead(403).end();return;}try{res.setHeader('Content-Type',file.endsWith('.js')?'text/javascript':file.endsWith('.css')?'text/css':'text/html');res.end(await fs.readFile(file));}catch{res.writeHead(404).end();}});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||undefined,headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1440,height:1000},reducedMotion:'reduce'}), errors=[],calls=[];
page.setDefaultTimeout(10000);
page.on('pageerror',e=>errors.push(e.message));
const now=new Date().toISOString(), project='/fixture/project';
const row={agent:'codex',id:'s1',project,title:'Cache explanation',first:now,last:now,prompts:1};
const hit={agent:'codex',session:'s1',project,title:row.title,at:now,text:'Write ahead logging explains durability. token=•••',kind:'answer',prompt:'Why is the cache safe?'};
const saved={id:'review-code',name:'Review selected changes',text:'Inspect the diff without changing files.',target:'paste',agent:'codex',blanks:[],broken:'',stamp:{modTime:1,size:50},last:{},used:'',fav:false};
let failSearch=false,failPrompts=false,failPlace=true,failEditor=false;
const panes=[{id:'%7',windowName:'same',window:1,index:0,dir:project,agent:'shell',active:true,windowActive:true},{id:'%8',windowName:'same',window:2,index:0,dir:project,agent:'shell',active:true,windowActive:false}];
await page.route('**/wails/custom.js',route=>route.fulfill({status:200,contentType:'text/javascript',body:''}));
await page.route('**/wails/runtime',async route=>{
 const body=route.request().postDataJSON(), method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.',''),args=body.args?.args||[];calls.push({method,args});let result=null;
 switch(method){
 case 'SettingsService.All':result={values:Object.fromEntries(Object.entries({'startup.view':'sessions','sidebar.mode':'pinned','sidebar.width':230,'ui.scale':1,'ui.motion':'reduce','ui.workspace_background':'off','terminal.background':'none'}).map(([k,value])=>[k,{value,source:'ui'}])),problems:[],path:'/fixture/config'};break;
 case 'SettingsService.Schema':case 'SessionsService.ProjectFavourites':case 'TerminalService.List':case 'InboxService.Get':case 'ConflictService.Find':case 'TaskService.List':case 'HiveService.List':case 'BrainService.Search':result=[];break;
 case 'UserConfigService.Get':result={path:'/fixture/config',keys:{}};break;
 case 'OverviewService.Get':case 'OverviewService.GetProject':result={agents:[],recent:[],daily:[],generatedAt:now};break;
 case 'BoardService.Get':result={items:[],paused:true};break;
 case 'RecoveryService.State':result={revision:'fixture',items:[],decided:true,invalid:false,problem:'',ui:{tabs:[]}};break;
 case 'RecoveryService.Current':result={tabs:[],ui:{tabs:[]}};break;
 case 'SessionsService.List':case 'SessionsService.ListProject':result=[row];break;
 case 'SessionsService.Get':result={...row,promptList:[{at:now,text:hit.prompt}],answerList:[{at:now,text:hit.text}],resume:'codex resume s1'};break;
 case 'SessionsService.Files':result=[{root:project,files:[{path:'src/test.go',abs:project+'/src/test.go',exists:true,last:now,writes:1,tools:['Edit']}]}];break;
 case 'TerminalService.OpenWorkspace':result={id:'workspace',title:'Workspace',dir:project};break;
 case 'TerminalService.WorkspacePanes':result=panes;break;
 case 'TerminalService.Place':if(failPlace){await route.fulfill({status:500,body:'Fixture launch failed'});return;}result=null;break;
 case 'TerminalService.RenameWindow':panes.find(p=>p.id===args[0]).windowName=args[1];break;
 case 'TerminalService.OpenFile':if(failEditor){await route.fulfill({status:500,body:'Fixture editor unavailable'});return;}result={reused:true};break;
 case 'SessionsService.Directories':result=[project];break;
 case 'SessionsService.SearchContent':if(failSearch){await route.fulfill({status:500,body:'Fixture search failed'});return;}result=args[4]==='prompts'?[]:[hit];break;
 case 'PromptService.List':if(failPrompts){await route.fulfill({status:500,body:'Fixture saved prompts failed'});return;}result={dir:'/fixture/prompts',exists:true,prompts:[saved]};break;
 case 'HiveService.Route':result={agent:'codex',why:'Fixture',candidates:[]};break;
 }
 await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(result)});
});
try{
 await page.goto(`http://127.0.0.1:${server.address().port}/`);
 async function command(text){await page.keyboard.press('Control+Space');await page.keyboard.press('Space');await page.getByRole('textbox',{name:'Find a command'}).fill(text);await page.keyboard.press('Enter');}
 await command('New terminal:');
 const dialog=page.getByRole('dialog',{name:'New terminal'});
 assert.equal(await dialog.getByRole('radiogroup',{name:'Placement'}).getByRole('radio',{checked:true}).getAttribute('data-value'),'window');
 const name=dialog.getByLabel('Window name',{exact:true});
 await dialog.getByLabel('Repository',{exact:true}).fill('/fixture/other');
 await dialog.getByRole('radio',{name:/Shell/}).click();
 await page.waitForFunction(()=>document.querySelector('input[aria-label="Window name"]')?.value==='other · shell');
 await name.fill('Manual name');await dialog.getByLabel('Repository',{exact:true}).fill(project);
 assert.equal(await name.inputValue(),'Manual name');
 await name.focus();await page.keyboard.press('Enter');await page.getByText(/Fixture launch failed/).waitFor();
 assert.equal(await name.inputValue(),'Manual name');
 await page.screenshot({path:`${output}/name-desktop.png`,fullPage:true});
 await page.setViewportSize({width:390,height:844});await page.screenshot({path:`${output}/name-narrow.png`,fullPage:true});
 assert.equal(await dialog.evaluate(el=>el.scrollWidth>el.clientWidth),false,'dialog fits narrow viewport');
 failPlace=false;await name.focus();await page.keyboard.press('Enter');await dialog.waitFor({state:'hidden'});
 const launches=calls.filter(c=>c.method==='TerminalService.Place');assert.equal(launches.length,2);assert(launches.every(c=>c.args[0].name==='Manual name'&&c.args[1]==='window'));
 await page.setViewportSize({width:1440,height:1000});
 await command('Switch terminal or pane');const picker=page.getByRole('dialog',{name:'Switch terminal'});await picker.getByRole('button',{name:/same/}).first().waitFor();
 await picker.getByRole('textbox').focus();await page.keyboard.press('Control+r');await page.getByRole('dialog',{name:'Rename tmux window'}).waitFor();
 await page.getByLabel('Window name',{exact:true}).fill('Renamed');await page.keyboard.press('Enter');
 await picker.waitFor();await picker.getByRole('button',{name:/Renamed/}).waitFor();
 assert.equal(panes[1].windowName,'same');assert.deepEqual(calls.find(c=>c.method==='TerminalService.RenameWindow').args,['%7','Renamed']);
 assert.match(await page.evaluate(()=>document.activeElement?.textContent),/Renamed/);
 await page.screenshot({path:`${output}/rename-desktop.png`,fullPage:true});await page.keyboard.press('Escape');
 await command('Sessions');
 await page.getByRole('tab',{name:'Files 1',exact:true}).click();
 const file=page.getByRole('button',{name:'Open in editor: /fixture/project/src/test.go:1'});await file.waitFor();await file.focus();await page.keyboard.press('Enter');
 await page.waitForFunction(()=>document.querySelector('button[aria-label="Open in editor: /fixture/project/src/test.go:1"]')?.disabled===false);
 assert.deepEqual(calls.find(c=>c.method==='TerminalService.OpenFile').args,['/fixture/project/src/test.go',1,project,'%7','']);
 failEditor=true;await file.click();await page.getByText(/Fixture editor unavailable/).waitFor();
 await page.screenshot({path:`${output}/editor-error.png`,fullPage:true});
 assert.deepEqual(errors,[]);console.log('PASS: default window, context suggestion, manual name, failed launch/retry, narrow layout, stable-ID rename/focus, keyboard editor action/error. '+output);
}catch(e){await page.screenshot({path:`${output}/failure.png`,fullPage:true});console.error('PAGE ERRORS',errors);console.error('LAST RPC',calls.slice(-12));throw e;}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
