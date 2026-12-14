// Actual rendered search/session components with synthetic RPCs. No backend,
// agents, transcript files or user settings are accessed.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const dist=path.resolve(fileURLToPath(new URL('../dist/',import.meta.url)));
const output=process.env.TRANSCRIPT_REVIEW_DIR||'/tmp/hivemind-transcripts';await fs.mkdir(output,{recursive:true});
const server=http.createServer(async(req,res)=>{const file=path.resolve(dist,'.'+(req.url==='/'?'/index.html':req.url.split('?')[0]));if(!file.startsWith(dist+path.sep)){res.writeHead(403).end();return;}try{res.setHeader('Content-Type',file.endsWith('.js')?'text/javascript':file.endsWith('.css')?'text/css':'text/html');res.end(await fs.readFile(file));}catch{res.writeHead(404).end();}});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||undefined,headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1440,height:1000},reducedMotion:'reduce'}), errors=[],calls=[];
page.on('pageerror',e=>errors.push(e.message));
const now=new Date().toISOString(), project='/fixture/project';
const row={agent:'codex',id:'s1',project,title:'Cache explanation',first:now,last:now,prompts:1};
const hit={agent:'codex',session:'s1',project,title:row.title,at:now,text:'Write ahead logging explains durability. token=•••',kind:'answer',prompt:'Why is the cache safe?'};
const saved={id:'review-code',name:'Review selected changes',text:'Inspect the diff without changing files.',target:'paste',agent:'codex',blanks:[],broken:'',stamp:{modTime:1,size:50},last:{},used:'',fav:false};
let failSearch=false,failPrompts=false,failExport=false,failSave=false;
const settings=Object.fromEntries(Object.entries({
 'startup.view':'sessions','sidebar.mode':'pinned','sidebar.width':230,
 'ui.scale':1,'ui.motion':'reduce','ui.workspace_background':'off','terminal.background':'none',
}).map(([k,value])=>[k,{value,source:'ui'}]));
const exported={token:"reviewed-snapshot",markdown:"# Session export\n\n"+"Full available transcript text. ".repeat(500)+"\n\nPrompt: contact [MASKED]\n\n## Command\nExit code: 0\n\n<details><summary>Tool output</summary><pre>token=[MASKED]</pre></details>\n",masked:2,filename:"session-export.md"};
await page.route('**/wails/custom.js',route=>route.fulfill({status:200,contentType:'text/javascript',body:''}));
await page.route('**/wails/runtime',async route=>{
 const body=route.request().postDataJSON(), method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.',''),args=body.args?.args||[];calls.push({method,args});let result=null;
 switch(method){
 case 'SettingsService.All':result={values:settings,problems:[],path:'/fixture/config'};break;
 case 'SettingsService.Set':settings[args[0]]={value:args[1],source:'ui'};break;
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
 const search=page.getByPlaceholder(/Search conversations…/);await search.fill('durability');
 await page.getByText(hit.text,{exact:true}).first().waitFor();
 await page.getByText('To: '+hit.prompt,{exact:true}).waitFor();
 const filter=page.getByLabel('Search content');await filter.getByRole('button',{name:'Prompts',exact:true}).click();
 await page.getByText('No matching messages',{exact:true}).waitFor();
 await filter.getByRole('button',{name:'Answers',exact:true}).focus();await page.keyboard.press('Enter');
 await page.getByText('To: '+hit.prompt,{exact:true}).waitFor();
 assert(calls.some(c=>c.method==='SessionsService.SearchContent'&&c.args[4]==='answers'));
 await page.getByText(hit.text,{exact:true}).first().click();
 await page.locator('.answers summary').click();await page.locator('.answer-text').waitFor();
 await page.screenshot({path:`${output}/search-desktop.png`,fullPage:true});
 const exportButton=page.getByRole('button',{name:'Export Markdown',exact:true});await exportButton.click();
 const exportDialog=page.getByRole('dialog',{name:'Export session',exact:true});
 await exportDialog.getByLabel('Masked Markdown preview').waitFor();
 assert.equal(await exportDialog.locator('mark').count(),2);
 const save=exportDialog.getByRole('button',{name:'Save Markdown',exact:true});assert(await save.isDisabled());
 await exportDialog.getByLabel('Export file path').fill('/fixture/reviewed.md');assert(await save.isDisabled());
 await exportDialog.getByLabel('I reviewed the masked preview').check();assert(await save.isEnabled());
 await page.setViewportSize({width:600,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));
 await page.screenshot({path:`${output}/export-narrow.png`,fullPage:true});
 assert(await exportDialog.evaluate(el=>[...document.querySelectorAll('aside.side .views button')].every(button=>{
   const r=button.getBoundingClientRect();
   return !document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)?.closest('aside.side');
 })), 'pinned sidebar must not paint above the modal or receive clicks');
 assert(await exportDialog.evaluate(el=>el.scrollWidth<=el.clientWidth+1),'export dialog has no horizontal overflow');
 failSave=true;await save.click();await exportDialog.getByText(/Fixture file already exists/).waitFor();
 failSave=false;await save.click();await exportDialog.getByText('Saved locally to',{exact:false}).waitFor();
 await exportDialog.getByRole('button',{name:'Done',exact:true}).click();
 await page.waitForFunction(()=>document.activeElement?.textContent==='Export Markdown');
 failExport=true;await exportButton.click();await page.getByText(/Fixture transcript unavailable/).waitFor();
 assert.equal(await page.getByRole('button',{name:'Save Markdown',exact:true}).count(),0);
 failExport=false;await page.getByRole('button',{name:'Retry preview',exact:true}).click();await page.getByLabel('Masked Markdown preview').waitFor();
 await page.keyboard.press('Escape');

 await page.setViewportSize({width:600,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));
 await search.focus();await page.screenshot({path:`${output}/search-narrow-pinned.png`,fullPage:true});
 assert(await page.locator('.sessions-view').evaluate(el=>el.scrollWidth<=el.clientWidth+1),'narrow Sessions has no horizontal overflow');
 // Check the reloaded value too. The sidebar updates optimistically before the save returns.
 async function toggleSidebar(hidden) {
  const refreshed=page.waitForResponse(r=>r.request().postData()?.includes('SettingsService.All'));
  await page.keyboard.press('Control+Shift+b');
  const {values}=await (await refreshed).json();
  assert.equal(values['sidebar.hidden']?.value,hidden);
  await page.locator('aside.side:not(.over)').waitFor({state:hidden?'detached':'visible'});
 }
 await toggleSidebar(true);
 await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));
 await page.screenshot({path:`${output}/search-narrow.png`,fullPage:true});
 await toggleSidebar(false);
 await page.setViewportSize({width:1440,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1'));
 failSearch=true;await search.fill('failure');await page.getByText(/Fixture search failed/).waitFor();assert.equal(await page.getByText('To: '+hit.prompt,{exact:true}).count(),0);
 failSearch=false;await page.keyboard.press('Control+k');
 const command=page.getByRole('textbox',{name:'Find a command'});await command.fill('Review selected changes');
 await page.getByRole('button',{name:/Saved prompt: Review selected changes/}).waitFor();await page.keyboard.press('Enter');
 await page.getByLabel('The prompt as it will be sent').waitFor();
 assert.equal(await page.getByLabel('The prompt as it will be sent').innerText(),saved.text);
 assert(!calls.some(c=>/\.(Paste|Start|Assign|Create|Send|OpenPane)$/.test(c.method)),'selecting a named prompt only opens its review form');
 await page.keyboard.press('Escape');await page.getByRole('dialog',{name:'Saved prompts',exact:true}).waitFor();await page.keyboard.press('Escape');await page.keyboard.press('Control+k');await page.getByRole('textbox',{name:'Find a command'}).focus();await page.keyboard.press('Tab');
 const palette=page.getByRole('dialog',{name:'Search conversations'}),query=palette.getByRole('textbox');await query.fill('durability');
 await palette.getByText('To: '+hit.prompt,{exact:true}).waitFor();
 await page.keyboard.press('Shift+Tab');assert.equal(await page.evaluate(()=>document.activeElement?.textContent),'Both');
 await palette.getByRole('button',{name:'Answers',exact:true}).focus();await page.keyboard.press('Enter');
 assert.equal(await palette.getByRole('button',{name:'Answers',exact:true}).getAttribute('aria-pressed'),'true');
 await page.screenshot({path:`${output}/palette-answers.png`,fullPage:true});
 await page.keyboard.press('Escape');failPrompts=true;await page.keyboard.press('Control+k');
 await page.getByText(/Could not load saved prompts:/).waitFor();
 assert.deepEqual(errors,[]);
 console.log('PASS: answer/prompt filters, associated prompt, masked answer display, errors, named snippet review without sending, keyboard filters and masked local export review/save/errors/focus. '+output);
}finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
