// Actual reactive inbox store with synthetic RPCs. No installed app, agents,
// private files, or terminal server are used.
import assert from 'node:assert/strict';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});
await server.listen();
const base=`http://127.0.0.1:${server.httpServer.address().port}`;
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});
const page=await browser.newPage();
const errors=[];page.on('pageerror',e=>errors.push(e.message));
let phase='initial-failure';
const observedAt='2026-11-04T10:00:00Z';
const claude={agent:'claude',session:'claude-root',project:'/fixture',title:'Known Claude session',pid:10,state:'working',since:observedAt,exact:true,why:'Working'};
const codex={agent:'codex',session:'codex-root',project:'/fixture',title:'Exact active Codex root',pid:20,state:'working',since:observedAt,exact:true,why:'Active daemon turn',discovery:'codex-daemon'};
await page.route(base+'/',r=>r.fulfill({contentType:'text/html',body:`<div id="sidebar"></div><main tabindex="-1"><div id="needs"></div></main><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js';import Sidebar from '/src/lib/Sidebar.svelte';import NeedsYou from '/src/lib/NeedsYou.svelte';import {inbox} from '/src/lib/inbox.svelte.ts';import '/src/styles/tokens.css';import '/src/app.css';const now=Date.now();const status={generatedAt:new Date(now).toISOString(),lastScan:new Date(now).toISOString(),agents:['claude','codex'].map(id=>({id,name:id,found:true,probed:true,binary:id,version:'fixture',plan:'',quotaFrom:'fixture',today:{tokens:0,cacheReadPct:0,sessions:1},skipped:0,windows:[]})),daily:[],recent:[]};mount(Sidebar,{target:document.getElementById('sidebar'),props:{status,now}});mount(NeedsYou,{target:document.getElementById('needs'),props:{variant:'pill'}});window.fixture={refresh:()=>inbox.refresh(),read:()=>({loaded:inbox.loaded,all:inbox.all,error:inbox.error,discovery:inbox.discovery,lines:inbox.all.map(i=>inbox.line(i,''))})};</script>`}));
await page.route('**/wails/custom.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
await page.route('**/wails/runtime',async route=>{
 const request=route.request().postDataJSON(),method=(request.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.','');
 let result=null;
 switch(method){
  case 'InboxService.Get':result=phase==='initial-failure'||phase==='ended'?[claude]:[claude,{...codex,...(phase==='backend-failure'||phase==='rpc-failure'?{stale:true,state:'pending',exact:false}: {})}];break;
  case 'SessionsService.LiveDiscovery':
   if(phase==='initial-failure'||phase==='rpc-failure'){await route.fulfill({status:500,body:'Fixture daemon status unavailable'});return;}
   result={error:phase==='backend-failure'?'Fixture daemon read failed':'',observedAt,stale:phase==='backend-failure',limited:true};break;
  case 'BoardService.Get':result={items:[],started:false,concurrency:2};break;
  case 'SessionsService.List':result=[{agent:'codex',id:'codex-root',title:'Retained Codex session',project:'/fixture',first:observedAt,last:observedAt,prompts:1,live:{pid:20,discovery:'codex-daemon',stale:true}}];break;
  case 'SettingsService.All':result={values:{},problems:[],path:'/fixture/config.toml'};break;
  case 'UserConfigService.Get':result={keys:{},path:'/fixture/config.toml'};break;
  default:result=[];
 }
 await route.fulfill({contentType:'application/json',body:JSON.stringify(result)});
});
try {
 await page.goto(base+'/');
 await page.waitForFunction(()=>window.fixture?.read().loaded);
 const read=()=>page.evaluate(()=>window.fixture.read());
 let state=await read();
 assert.equal(state.all.length,1,'discovery failure must preserve independently read Claude sessions');
 assert.match(state.discovery?.error||'',/Fixture daemon status unavailable/);
 assert.equal(state.discovery.stale,true);
 assert.equal(state.discovery.observedAt,'','initial failed read must not invent a successful observation');
 assert.equal(state.error,'','discovery error has its own notice and must not fail the whole inbox');
 assert.match(await page.locator('.sidebar-needs').getAttribute('aria-label'),/incomplete|unavailable/i);
 assert.equal(await page.locator('.sidebar-needs .count').textContent(),'!');
 assert.match(await page.locator('.needs.pill .trigger').textContent(),/incomplete|unavailable/i);
 await page.getByRole('button',{name:/^Claude: Working\./}).waitFor();
 await page.getByRole('button',{name:/^Codex: Discovery unavailable\./}).waitFor();
 await page.locator('.needs.pill .trigger').click();
 assert.doesNotMatch(await page.locator('.needs.pill .pop').textContent(),/Nobody is waiting/);
 assert.match(await page.locator('.needs.pill .pop').textContent(),/Codex discovery unavailable/);
 await page.keyboard.press('Escape');
 phase='success';await page.evaluate(()=>window.fixture.refresh());state=await read();
 assert.deepEqual(state.all.map(i=>i.session),['claude-root','codex-root']);
 assert.equal(state.all[1].pane,undefined,'daemon metadata must not invent a terminal');
 assert.deepEqual(state.discovery,{error:'',observedAt,stale:false,limited:true});
 phase='backend-failure';await page.evaluate(()=>window.fixture.refresh());state=await read();
 assert.equal(state.all.length,2);assert.equal(state.all[1].stale,true);
 assert.equal(state.discovery.error,'Fixture daemon read failed');assert.equal(state.discovery.stale,true);
 assert.match(state.lines[1],/last known/i,'retained daemon activity must not be labelled currently working');
 await page.getByRole('button',{name:/^Claude: Working\./}).waitFor();
 await page.getByRole('button',{name:/^Codex: Last known session state\./}).waitFor();
 await page.getByRole('button',{name:'Sessions',exact:true}).hover();
 const sessionPreview=page.getByRole('dialog',{name:'Sessions preview',exact:true});
 await sessionPreview.getByText(/Not verified · Last known session/).waitFor();
 assert.doesNotMatch(await sessionPreview.textContent(),/· Running ·/);
 await page.keyboard.press('Escape');
 phase='rpc-failure';await page.evaluate(()=>window.fixture.refresh());state=await read();
 assert.equal(state.all.length,2);assert.equal(state.discovery.observedAt,observedAt);assert.equal(state.discovery.limited,true);
 assert.match(state.discovery.error,/Fixture daemon status unavailable/);assert.equal(state.discovery.stale,true);
 phase='ended';await page.evaluate(()=>window.fixture.refresh());state=await read();
 assert.deepEqual(state.all.map(i=>i.session),['claude-root']);assert.equal(state.discovery.error,'');assert.equal(state.discovery.stale,false);
 assert.deepEqual(errors,[]);
 console.log('PASS live discovery: independent results, explicit first failure, retained stale metadata, recovery, no terminal guess');
} finally {await browser.close();await server.close();}
