// Actual session detail and picker with synthetic daemon observations only.
import assert from 'node:assert/strict';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});await server.listen();
const base=`http://127.0.0.1:${server.httpServer.address().port}`;
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});
try {
 for(const stale of [true,false]){
  const page=await browser.newPage(),errors=[],mutations=[];page.setDefaultTimeout(10000);page.on('pageerror',e=>errors.push(e.message));
  const at=new Date().toISOString(),live={pid:20,discovery:'codex-daemon',stale},row={agent:'codex',id:'fixture-root',title:'Daemon conversation',project:'/fixture',first:at,last:at,prompts:3,live};
  await page.route(base+'/',r=>r.fulfill({contentType:'text/html',body:`<main tabindex="-1"><div id="detail"></div></main><div id="picker"></div><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js';import SessionPreview from '/src/lib/SessionPreview.svelte';import WorkspacePicker from '/src/lib/WorkspacePicker.svelte';import {nav} from '/src/lib/nav.svelte.ts';import {inbox} from '/src/lib/inbox.svelte.ts';import {commands} from '/src/lib/keys/commands.svelte.ts';import '/src/styles/tokens.css';import '/src/app.css';mount(SessionPreview,{target:document.getElementById('detail'),props:{agent:'codex',id:'fixture-root',now:Date.now()}});mount(WorkspacePicker,{target:document.getElementById('picker'),props:{now:Date.now()}});window.fixture={ready:()=>inbox.loaded,picker:()=>nav.picker='sessions',command:id=>commands.get(id)?.run({list:null})};</script>`}));
  await page.route('**/wails/custom.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
  await page.route('**/wails/runtime',async route=>{
   const req=route.request().postDataJSON(),method=(req.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.','');let result=[];
   switch(method){
    case 'SessionsService.Get':result={...row,promptList:[{at,text:'Fixture prompt'}],answerList:[],resume:'codex resume fixture-root'};break;
    case 'SessionsService.List':result=[row];break;
    case 'InboxService.Get':result=[{agent:row.agent,session:row.id,project:row.project,title:row.title,pid:20,discovery:'codex-daemon',stale,state:stale?'pending':'working',exact:!stale,since:at,why:'Fixture observation',context:{tokens:100,limit:1000,at,stale:false,source:'Fixture context'}}];break;
    case 'SessionsService.LiveDiscovery':result={error:stale?'Fixture discovery unavailable':'',observedAt:at,stale,limited:true};break;
    case 'BoardService.Get':result={items:[],started:false,concurrency:2};break;
    case 'SettingsService.All':result={values:{},problems:[],path:'/fixture/config'};break;
    case 'UserConfigService.Get':result={keys:{},path:'/fixture/config'};break;
    default:if(/\.(Place|Open|Resume|Jump|Paste|Write|ToClipboard|Start|Create)/.test(method))mutations.push(method);
   }
   await route.fulfill({contentType:'application/json',body:JSON.stringify(result)});
  });
  await page.goto(base+'/');await page.locator('.preview .title').waitFor();await page.waitForFunction(()=>window.fixture?.ready());
  assert.match(await page.locator('.preview .meta').textContent(),stale?/last known session.*not verified/i:/active in Codex/i);
  const blocked=page.getByRole('button',{name:stale?'Live state unavailable':'Terminal mapping unavailable',exact:true});assert(await blocked.isDisabled());
  assert.equal(await page.getByRole('button',{name:'Resume in terminal',exact:true}).count(),0);
  assert(await page.getByRole('button',{name:'Copy default resume command',exact:true}).isDisabled());
  if(stale){assert.match(await page.getByRole('meter',{name:'Observed context window usage'}).getAttribute('aria-valuetext'),/stale observation/);await page.getByText('Read failed',{exact:true}).waitFor();}
  for(const command of ['session.resume','session.copy','session.jump'])await page.evaluate(command=>window.fixture.command(command),command);
  assert.match(await page.locator('.preview .note').textContent(),stale?/not be verified/i:/terminal.*match/i);
  await page.evaluate(()=>window.fixture.picker());const picker=page.getByRole('dialog',{name:'Open a session',exact:true});await picker.locator('[data-row="0"]').waitFor();
  assert.match(await picker.locator('[data-row="0"] .action').textContent(),stale?/Not verified/:/Active.*unmapped/);
  await picker.locator('[data-row="0"]').click();await picker.getByText(stale?/Live state could not be verified/:/terminal cannot be matched/).waitFor();
  assert.deepEqual(mutations,[],'unknown/active daemon state must never launch a duplicate session');assert.deepEqual(errors,[]);await page.close();
 }
 console.log('PASS session detail and picker: stale/daemon labels, context freshness, blocked resume/copy/jump');
}finally{await browser.close();await server.close();}
