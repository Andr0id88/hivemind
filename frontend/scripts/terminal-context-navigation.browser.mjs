// Actual App, keyboard dispatcher, AgentMenu and terminal-scoped context dialog.
// Synthetic RPC and terminal output only; no provider or real tmux is contacted.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const out=process.env.CONTEXT_NAV_REVIEW_DIR||'/tmp/context-navigation';await fs.mkdir(out,{recursive:true});
const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});await server.listen();const base=`http://127.0.0.1:${server.httpServer.address().port}`;
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1280,height:1000},reducedMotion:'reduce'});page.setDefaultTimeout(12000);const errors=[],calls=[];page.on('pageerror',e=>errors.push(e.message));const now=new Date().toISOString();
await page.route(base+'/',r=>r.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js';import App from '/src/App.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(App,{target:document.getElementById('app')});</script></body></html>`}));
await page.route('**/wails/custom.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
await page.route('**/wails/runtime',async route=>{
 const body=route.request().postDataJSON(),method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.',''),args=body.args?.args||[];calls.push({method,args});let result=null;
 switch(method){
 case 'SettingsService.All':result={values:Object.fromEntries(Object.entries({'startup.view':'overview','sidebar.mode':'rail','ui.scale':1,'ui.motion':'reduce','terminal.background':'none'}).map(([k,value])=>[k,{value,source:'ui'}])),problems:[],path:'/fixture/config.toml'};break;
 case 'UserConfigService.Get':result={keys:{'terminal.context':['alt+c']},path:'/fixture/config.toml'};break;
 case 'OverviewService.Get':case 'OverviewService.GetProject':result={agents:[],recent:[],daily:[],generatedAt:now};break;
 case 'InboxService.Get':result=[{agent:'codex',session:'fixture-session',project:'/fixture',title:'Fixture session',pid:101,pane:{id:'%1',socket:'fixture'},state:'working',since:now,exact:true,why:'Fixture process',context:{tokens:64000,limit:128000,at:now,stale:false,source:'Fixture observation'}}];break;
 case 'BoardService.Get':result={items:[],started:false,concurrency:2};break;
 case 'RecoveryService.State':result={revision:'fixture',items:[],decided:true,invalid:false,problem:'',ui:{tabs:[]}};break;
 case 'RecoveryService.Current':result={tabs:[],ui:{tabs:[]}};break;
 case 'AnalyticsService.Budgets':result={repositories:[],from:now,to:now};break;
 case 'InstallHealthService.Get':result={initialSetup:false};break;
 case 'ModelService.GoophyHealth':result='login';break;
 case 'ModelService.Choices':result={current:{model:'goophy/coder',source:'/fixture/opencode.json'},catalogError:'One provider is unavailable',models:[{name:'goophy/large',recent:false}]};break;
 case 'PairService.IsPartner':result=false;break;
 case 'TerminalService.WorkspacePanes':result=[{id:'%1',agent:'codex',session:'fixture-session',dir:'/fixture',active:true,windowActive:true,dead:false,pid:101}];break;
 case 'TerminalService.Output':result={entries:[],missed:false};break;
 case 'SettingsService.Set':case 'SettingsService.Focus':case 'TerminalService.Resize':break;
 default:if(/\.(List|Search|Get|Find|Directories|Schema|ProjectFavourites)$/.test(method))result=[];
 }
 await route.fulfill({contentType:'application/json',body:JSON.stringify(result)});
});
async function state(){return page.evaluate(async()=>{const {nav}=await import('/src/lib/nav.svelte.ts');const {keys}=await import('/src/lib/keys/keys.svelte.ts');return {view:nav.view,context:nav.terminalContext,modal:keys.modal}})}
try{
 await page.goto(base+'/');await page.getByRole('heading',{name:'Overview',exact:true}).waitFor();await page.waitForFunction(async()=>(await import('/src/lib/keys/keys.svelte.ts')).keys.keysFor('terminal.context').includes('alt+c'));
 await page.getByRole('main').focus();await page.keyboard.press('Alt+c');assert.deepEqual(await state(),{view:'overview',context:false,modal:false},'custom terminal-only shortcut cannot activate an invisible modal');
 await page.evaluate(async()=>{const {terminals}=await import('/src/lib/terminals.svelte.ts');await terminals.recover([{id:'fixture-terminal',title:'Fixture terminal',dir:'/fixture',kind:'workspace',savedTab:'workspace'}],{active:'workspace',tabs:['workspace']})});
 await page.getByRole('main').focus();await page.keyboard.press('Control+Space');await page.keyboard.press('a');await page.getByRole('dialog',{name:'Agent',exact:true}).waitFor();await page.keyboard.press('x');
 const context=page.getByRole('dialog',{name:'Active terminal context',exact:true});await context.waitFor();await context.getByText(/64.*128.*50%/).waitFor();assert.deepEqual(await state(),{view:'terminals',context:true,modal:true});await page.waitForFunction(()=>document.activeElement?.closest('[role=dialog]')?.getAttribute('aria-label')==='Active terminal context');
 await page.screenshot({path:out+'/opened-from-overview.png'});await page.keyboard.press('Escape');await context.waitFor({state:'hidden'});await page.waitForFunction(()=>!!document.activeElement?.closest('.xterm'));assert.deepEqual(await state(),{view:'terminals',context:false,modal:false});
 await page.getByRole('main').focus();await page.keyboard.press('Alt+c');await context.waitFor();await page.getByRole('main').focus();await page.keyboard.press('Escape');await context.waitFor({state:'hidden'});await page.waitForFunction(()=>!!document.activeElement?.closest('.xterm'));
 // OpenCode remains an explicit choice. Model warnings and the selected provider reach the partner path.
 await page.getByRole('main').focus();await page.keyboard.press('Control+Space');await page.keyboard.press('a');await page.getByRole('dialog',{name:'Agent',exact:true}).waitFor();await page.keyboard.press('o');
 const partner=page.getByRole('listbox',{name:'Partner'});await partner.waitFor();assert(!/opencode/.test(await partner.getByRole('option',{selected:true}).innerText()));
 await page.keyboard.press('ArrowUp');assert.equal((await partner.getByRole('option',{selected:true}).innerText()).trim(),'opencode');
 await page.getByRole('status').filter({hasText:'goophy login'}).waitFor();
 const recheck=page.getByRole('button',{name:'Check Goophy again'});await recheck.focus();await recheck.press('Enter');
 await page.getByRole('status').filter({hasText:'goophy login'}).waitFor();
 assert.equal(calls.filter(c=>c.method==='ModelService.GoophyHealth').length,2);
 assert(!calls.some(c=>c.method==='PairService.Open'));
 await page.keyboard.press('m');await page.getByText('One provider is unavailable').waitFor();
 const search=page.getByLabel('Find a model');await search.fill('large');await search.press('Enter');
 await partner.getByRole('option',{selected:true}).filter({hasText:'goophy/large'}).waitFor();await page.keyboard.press('Enter');await partner.waitFor({state:'hidden'});
 const open=calls.find(c=>c.method==='PairService.Open');assert.equal(open.args[0],'opinion');assert.deepEqual(open.args.slice(2),['opencode','goophy/large']);
 await page.evaluate(async()=>{(await import('/src/lib/keys/global.ts')).go('sessions')});await page.getByRole('heading',{name:'Sessions',exact:true}).waitFor();await page.getByRole('main').focus();await page.keyboard.press('Alt+c');assert.deepEqual(await state(),{view:'sessions',context:false,modal:false});
 assert.deepEqual(errors,[]);assert(!calls.some(c=>/TerminalService\.(Open|Place|Send|OpenWorkspace)|IssueService\.(Start|Resume)/.test(c.method)));console.log('PASS context navigation: custom shortcut guarded outside Terminals, global Agent menu opens terminal-scoped dialog, Escape restores terminal focus, valid shortcut still opens dialog. '+out);
}catch(e){await page.screenshot({path:out+'/failure.png'});await fs.writeFile(out+'/failure.json',JSON.stringify({errors,calls,body:await page.locator('body').innerText()},null,2));throw e}finally{await browser.close();await server.close()}
