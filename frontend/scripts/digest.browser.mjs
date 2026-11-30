// Actual rendered Analytics digest with synthetic RPCs. No backend,
// agents, transcript files or user settings are accessed.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const dist=path.resolve(fileURLToPath(new URL('../dist/',import.meta.url)));
const output=process.env.DIGEST_REVIEW_DIR||'/tmp/hivemind-digest';await fs.mkdir(output,{recursive:true});
const server=http.createServer(async(req,res)=>{const file=path.resolve(dist,'.'+(req.url==='/'?'/index.html':req.url.split('?')[0]));if(!file.startsWith(dist+path.sep)){res.writeHead(403).end();return;}try{res.setHeader('Content-Type',file.endsWith('.js')?'text/javascript':file.endsWith('.css')?'text/css':'text/html');res.end(await fs.readFile(file));}catch{res.writeHead(404).end();}});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||undefined,headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1440,height:1000},reducedMotion:'reduce'}), errors=[],calls=[];
page.on('pageerror',e=>errors.push(e.message));
const now=new Date().toISOString(), project='/fixture/project';
const row={agent:'codex',id:'s1',project,title:'Cache explanation',first:now,last:now,prompts:1};
const hit={agent:'codex',session:'s1',project,title:row.title,at:now,text:'Write ahead logging explains durability. token=•••',kind:'answer',prompt:'Why is the cache safe?'};
const saved={id:'review-code',name:'Review selected changes',text:'Inspect the diff without changing files.',target:'paste',agent:'codex',blanks:[],broken:'',stamp:{modTime:1,size:50},last:{},used:'',fav:false};
let failSearch=false,failPrompts=false,failExport=false,failSave=true;
const digestText='# Hivemind daily digest\n\n2026-01-01\n\n| Repository | Agent | Sessions | Tokens |\n| demo | Claude | 2 | 1000 |\n\n1 started · 1 merged.\nNo prompt or command bodies.';
const exported={token:"reviewed-snapshot",markdown:"# Session export\n\nPrompt: contact [MASKED]\n\n## Command\nExit code: 0\n\n<details><summary>Tool output excerpt</summary><pre>token=[MASKED]</pre></details>\n",masked:2,filename:"session-export.md"};
await page.route('**/wails/custom.js',route=>route.fulfill({status:200,contentType:'text/javascript',body:''}));
await page.route('**/wails/runtime',async route=>{
 const body=route.request().postDataJSON(), method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.',''),args=body.args?.args||[];calls.push({method,args});let result=null;
 switch(method){
 case 'SettingsService.All':result={values:Object.fromEntries(Object.entries({'startup.view':'analytics','sidebar.mode':'pinned','sidebar.width':230,'ui.scale':1,'ui.motion':'reduce','ui.workspace_background':'off','terminal.background':'none'}).map(([k,value])=>[k,{value,source:'ui'}])),problems:[],path:'/fixture/config'};break;
 case 'AnalyticsService.Report':case 'AnalyticsService.ReportProject':result={byAgent:[],byProject:[],byModel:[],topCalls:[],total:{calls:0},priceAsOf:'2026-09-25'};break;
 case 'AnalyticsService.Waste':case 'AnalyticsService.WasteProject':result=[];break;
 case 'AnalyticsService.Digest':result=digestText+'\n'+args[0]+(args[1]?' seven-day period':' daily period');break;
 case 'AnalyticsService.SaveDigest':if(failSave){await route.fulfill({status:500,body:'Fixture destination already exists'});return;}result=args[3];break;
 case 'SettingsService.Schema':case 'SessionsService.ProjectFavourites':case 'TerminalService.List':case 'InboxService.Get':case 'ConflictService.Find':case 'TaskService.List':case 'HiveService.List':case 'BrainService.Search':result=[];break;
 case 'UserConfigService.Get':result={path:'/fixture/config',keys:{}};break;
 case 'OverviewService.Get':case 'OverviewService.GetProject':result={agents:[],recent:[],daily:[],generatedAt:now};break;
 case 'BoardService.Get':result={items:[],paused:true};break;
 case 'RecoveryService.State':result={revision:'fixture',items:[],decided:true,invalid:false,problem:'',ui:{tabs:[]}};break;
 case 'RecoveryService.Current':result={tabs:[],ui:{tabs:[]}};break;
 case 'SessionsService.List':case 'SessionsService.ListProject':result=[row];break;
 case 'SessionsService.Get':result={...row,promptList:[{at:now,text:hit.prompt}],answerList:[{at:now,text:hit.text}],resume:'codex resume s1'};break;
 case 'SessionsService.PreviewExport':if(failExport){await route.fulfill({status:500,body:'Fixture transcript unavailable'});return;}result=exported;break;
 case 'SessionsService.SaveExport':if(failSave){await route.fulfill({status:500,body:'Fixture file already exists'});return;}assert.equal(args[0],exported.token);result=args[1];break;
 case 'SessionsService.Files':result=[];break;
 case 'SessionsService.Directories':result=[project];break;
 case 'SessionsService.SearchContent':if(failSearch){await route.fulfill({status:500,body:'Fixture search failed'});return;}result=args[4]==='prompts'?[]:[hit];break;
 case 'PromptService.List':if(failPrompts){await route.fulfill({status:500,body:'Fixture saved prompts failed'});return;}result={dir:'/fixture/prompts',exists:true,prompts:[saved]};break;
 case 'HiveService.Route':result={agent:'codex',why:'Fixture',candidates:[]};break;
 }
 await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(result)});
});
try{
 await page.goto(`http://127.0.0.1:${server.address().port}/`);
 const open=page.getByRole('button',{name:'Daily digest',exact:true});await open.click();
 const dialog=page.getByRole('dialog',{name:'Daily digest',exact:true});
 const preview=dialog.getByRole('region',{name:'Digest Markdown preview'});await preview.waitFor();
 assert(calls.some(c=>c.method==='AnalyticsService.Digest'&&c.args[0]===''&&c.args[1]===false));
 await dialog.getByLabel('Digest day',{exact:true}).fill('2026-01-01');
 await dialog.getByLabel('Seven days ending on this day',{exact:true}).check();
 const save=dialog.getByRole('button',{name:'Save digest',exact:true});assert(await save.isDisabled());
 await dialog.getByRole('button',{name:'Generate digest',exact:true}).click();
 await page.waitForFunction(()=>document.querySelector('pre')?.textContent.includes('seven-day period'));
 await dialog.getByLabel('Digest file path',{exact:true}).fill('/fixture/standup.md');await save.focus();await page.keyboard.press('Enter');
 await dialog.getByText(/Fixture destination already exists/).waitFor();assert.equal(await dialog.getByLabel('Digest file path').inputValue(),'/fixture/standup.md');
 await page.screenshot({path:`${output}/digest-desktop.png`,fullPage:true});
 await page.setViewportSize({width:600,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));
 assert.equal(await dialog.evaluate(el=>el.scrollWidth>el.clientWidth+1),false);
 await page.screenshot({path:`${output}/digest-narrow.png`,fullPage:true});
 failSave=false;await save.click();await dialog.getByText('Saved locally to',{exact:false}).waitFor();
 const saved=calls.filter(c=>c.method==='AnalyticsService.SaveDigest');assert.deepEqual(saved.at(-1).args,['2026-01-01',true,'','/fixture/standup.md']);
 await dialog.getByRole('button',{name:'Close',exact:true}).click();await page.waitForFunction(()=>document.activeElement?.textContent==='Daily digest');
 assert.deepEqual(errors,[]);console.log('PASS: digest selection, generation, local path, no-overwrite error/retry, keyboard, narrow160%, focus restoration. '+output);
}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
