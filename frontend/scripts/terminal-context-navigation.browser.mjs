// Actual App, keyboard dispatcher, AgentMenu and terminal-scoped context dialog.
// Synthetic RPC and terminal output only; no provider or real tmux is contacted.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const out=process.env.CONTEXT_NAV_REVIEW_DIR||'/tmp/context-navigation';await fs.mkdir(out,{recursive:true});
const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});await server.listen();const base=`http://127.0.0.1:${server.httpServer.address().port}`;
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN,headless:true,args:['--no-sandbox']});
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
 case 'PasteService.Save': result={path:'/fixture/paste-'+calls.filter(c=>c.method===method).length+'.png'};break;
 case 'TerminalService.Output':result={entries:[],missed:false};break;
 case 'SettingsService.Set':case 'SettingsService.Focus':case 'TerminalService.Resize':break;
 default:if(/\.(List|Search|Get|Find|Directories|Schema|ProjectFavourites)$/.test(method))result=[];
 }
 await route.fulfill({contentType:'application/json',body:JSON.stringify(result)});
});
async function state(){return page.evaluate(async()=>{const {nav}=await import('/src/lib/nav.svelte.ts');const {keys}=await import('/src/lib/keys/keys.svelte.ts');return {view:nav.view,context:nav.terminalContext,modal:keys.modal}})}
try{
 await page.goto(base+'/');await page.getByRole('heading',{name:'Overview',exact:true}).waitFor();
 const shortcuts = await page.evaluateHandle(async () => (await import('/src/lib/keys/keys.svelte.ts')).keys);
 try {
  await page.waitForFunction(keys => keys.keysFor('terminal.context').includes('alt+c'), shortcuts);
 } finally {
  await shortcuts.dispose();
 }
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
 await page.evaluate(async()=>{(await import('/src/lib/keys/global.ts')).go('terminals')});
 await page.waitForFunction(()=>!!document.activeElement?.closest('.xterm'));
 await checkTerminalImages(page, calls, out);
 assert.deepEqual(errors,[]);
}catch(e){await page.screenshot({path:out+'/failure.png'});await fs.writeFile(out+'/failure.json',JSON.stringify({errors,calls,body:await page.locator('body').innerText()},null,2));throw e}finally{await browser.close();await server.close()}

async function checkTerminalImages(page, calls, out) {
  const send = () => calls.filter(c => c.method === 'TerminalService.Send').map(c => Buffer.from(c.args[1], 'base64').toString()).join('');
  const images = page.getByLabel('Images pasted into this prompt');
  const host = page.locator('.host .xterm').first();
  await host.evaluate(async el => {
    const transfer = new DataTransfer();
    for (const name of ['before.png', 'after.png']) {
      const canvas = document.createElement('canvas');
      canvas.width = 1280; canvas.height = 720;
      const ctx = canvas.getContext('2d');
      ctx.fillStyle = '#172239'; ctx.fillRect(0, 0, 1280, 720);
      ctx.fillStyle = '#9adfcf'; ctx.font = '36px sans-serif'; ctx.fillText(name, 60, 90);
      const blob = await new Promise(resolve => canvas.toBlob(resolve));
      transfer.items.add(new File([blob], name, { type: 'image/png' }));
    }
    el.dispatchEvent(new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData: transfer }));
  });
  await images.waitFor();
  await page.waitForFunction(() => document.querySelectorAll('.chip').length === 2, null, { timeout: 3000 });
  const first = images.getByRole('button', { name: /Inspect.*before.png/ });
  await first.click();
  const dialog = page.getByRole('dialog', { name: 'Pasted images' });
  await dialog.getByRole('img', { name: 'before.png' }).waitFor();
  await page.keyboard.press('ArrowRight');
  await dialog.getByRole('img', { name: 'after.png' }).waitFor();
  await dialog.getByText('1280 × 720').waitFor();
  assert(await dialog.evaluate(el=>el.contains(document.activeElement)),'switching images lost dialog focus');
  await page.keyboard.press('w');
  await dialog.getByRole('button', { name: 'Fit width', pressed: true }).waitFor({timeout:2000});
  await page.keyboard.press('z');
  await dialog.getByRole('button', { name: 'Actual size', pressed: true }).waitFor();
  await page.keyboard.press('?');
  const shortcuts=page.getByRole('dialog',{name:'Preview shortcuts'});
  await shortcuts.waitFor();await page.keyboard.press('Escape');await shortcuts.waitFor({state:'hidden'});
  await dialog.waitFor();
  await page.waitForFunction(()=>document.activeElement?.closest('[aria-label="Pasted images"]'));
  await page.keyboard.press('1');
  await dialog.getByRole('button', { name: 'Actual size', pressed: true }).waitFor();
  await page.keyboard.press('0');
  for (const width of [3408, 420]) {
    await page.setViewportSize({ width, height: width > 500 ? 1380 : 780 });
    await dialog.getByRole('img', { name: 'after.png' }).waitFor();
    assert(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth + 1));
    await page.screenshot({path:out+'/pasted-'+width+'.png'});
  }
  await page.keyboard.press('Escape');
  await page.waitForFunction(() => !!document.activeElement?.closest('.xterm'));
  assert.equal(send(), '/fixture/paste-1.png /fixture/paste-2.png ', 'inspection never submits or changes the prompt');
  await page.setViewportSize({width:1280,height:1000});
  await page.keyboard.press('Control+Shift+f');
  const search = page.getByRole('textbox', {name:'Find a command'});
  await search.fill('Inspect pasted images');
  await search.press('Enter');
  await dialog.waitFor();
  await page.keyboard.press('Escape');
  await page.waitForFunction(() => !!document.activeElement?.closest('.xterm'));
  await page.keyboard.press('Enter');
  await images.waitFor({state:'hidden'});
  assert.equal(send(), '/fixture/paste-1.png /fixture/paste-2.png \r');
  await host.evaluate(el=>{
    const clipboardData=new DataTransfer();
    clipboardData.items.add(new File(['mock image'],'first.png',{type:'image/png'}));
    clipboardData.items.add(new File(['unsupported'],'second.bmp',{type:'image/bmp'}));
    el.dispatchEvent(new ClipboardEvent('paste',{bubbles:true,cancelable:true,clipboardData}));
    // Queue Enter on xterm before the pause moves focus to Resume input.
    el.querySelector('textarea').dispatchEvent(new KeyboardEvent('keydown',{key:'Enter',code:'Enter',keyCode:13,bubbles:true,cancelable:true}));
  });
  await page.getByText(/Input paused.*second.bmp/).waitFor({timeout:3000});
  assert.equal(send(), '/fixture/paste-1.png /fixture/paste-2.png \r','unsupported clipboard item must block a partial send');
  await page.getByRole('button',{name:'Resume input'}).click();
  await host.evaluate(el=>{
    const dataTransfer=new DataTransfer();
    dataTransfer.items.add(new File(['not an image'],'notes.txt',{type:'text/plain'}));
    dataTransfer.items.add(new File(['image'],'extra.png',{type:'image/png'}));
    el.dispatchEvent(new DragEvent('drop',{bubbles:true,cancelable:true,dataTransfer}));
  });
  await page.getByText(/Input paused.*notes.txt/).waitFor();
  assert.equal(calls.filter(c=>c.method==='PasteService.Save').length,2,'invalid batch must not partially attach');
  await images.waitFor({state:'hidden'});
  console.log('PASS terminal images, order, inspection, focus, keyboard submit and invalid drop');
}
