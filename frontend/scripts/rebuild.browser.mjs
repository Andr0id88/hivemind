// Real Svelte UI with mocked build/restart calls. No compiler or app restart is invoked.
// Run with Vite on REBUILD_TEST_URL and PLAYWRIGHT_MODULE pointing to Playwright.
import assert from 'node:assert/strict';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const base = process.env.REBUILD_TEST_URL || 'http://127.0.0.1:9257';
const browser = await chromium.launch({executablePath:process.env.BROWSER_EXECUTABLE || '/usr/bin/microsoft-edge',headless:true,args:['--no-sandbox','--disable-features=LocalNetworkAccessChecks']});
const errors = [];
async function open(phase = '') {
  const page = await browser.newPage({viewport:{width:1280,height:1000}});
  page.setDefaultTimeout(12000);
  page.on('pageerror', e => errors.push(e.message));
  await page.emulateMedia({reducedMotion:'reduce'});
  await page.addInitScript(phase => {
    window.calls = []; window.restartError = ''; window.clipboard = '';
    window.build = {directory:'/home/alex/projects/hivemind',phase,log:phase ? 'Attached to existing build\n' : '',error:'',canRestart:true,startedAt:0,finishedAt:0};
  }, phase);
  await page.route(base+'/',r=>r.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js'; import App from '/scripts/fixtures/rebuild.svelte'; import '/src/styles/tokens.css'; import '/src/app.css'; mount(App,{target:document.getElementById('app')});</script></body></html>`}));
  await page.route('**/src/lib/keys/global.ts',r=>r.fulfill({contentType:'text/javascript',body:'export const go=()=>{};'}));
  await page.route('**/src/lib/dictation.svelte.ts',r=>r.fulfill({contentType:'text/javascript',body:'export const dictation={text:""};'}));
  await page.route('**/src/lib/api/rpc.ts',r=>r.fulfill({contentType:'text/javascript',body:`
    export const errText=e=>e.message;
    export const service=name=>async(method,...args)=>{
      window.calls.push({name,method,args});
      if(name==='PasteService') {window.clipboard=args[0];return;}
      if(name==='UpdateService'&&method==='Status')return {version:'dev',revision:'32a0b1b',dev:true,latest:'v0.20.1',checkedAt:Date.now(),phase:'idle'};
      if(name==='TerminalService'){if(method==='RestartTerminals')return [{id:'term-42',title:'Shell · fixture',dir:'/home/alex',pid:4042,started:'2026-11-05T12:00:00Z'}];if(method==='CloseRestartTerminals')return;}
      if(name!=='DeveloperService')return;
      if(method==='Status')return {...window.build};
      if(method==='Source')return {saved:'',detected:window.build.directory,resolved:window.build.directory,executable:'/home/alex/.local/bin/hivemind',branch:'main',head:'32a0b1b98aa53df7593f989fe614f2b83df22145',dirty:true,problem:''};
      if(method==='Build')window.build={...window.build,branch:'main',head:'32a0b1b98aa53df7593f989fe614f2b83df22145',dirty:true,executable:'/home/alex/.local/bin/hivemind',phase:'building',error:'',startedAt:Date.now()-65000,finishedAt:0,log:'[12:00:00] Starting Hivemind rebuild\\nSource: /home/alex/projects/hivemind\\n\\n$ make desktop hive --trace BUILD_FLAGS=-v\\nMakefile:29: update target frontend\\n> vite build --mode production\\nTransforming modules…\\n'};
      if(method==='Restart'){if(window.restartError)throw Error(window.restartError);window.build.phase='restarting';}
      if(method==='Cancel')window.build={...window.build,phase:'cancelled',finishedAt:Date.now(),log:window.build.log+'\\nBuild cancelled. The running version is unchanged.\\n'};
    };`}));
  await page.goto(base+'/');
  return page;
}
const calls = (p,method)=>p.evaluate(method=>window.calls.filter(c=>c.method===method),method);
const click = (p,name)=>p.getByRole('button',{name,exact:true}).click();
async function complete(page) {await page.evaluate(()=>window.build={...window.build,phase:'ready',finishedAt:Date.now(),log:window.build.log+'\nBuild completed in 1m5s.\n'});}
try {
  let p = await open();
  await click(p,'Rebuild & reload');
  await p.getByRole('heading',{name:'Building your changes'}).waitFor();
  assert.equal(await p.getByRole('dialog').getByRole('tablist').count(),0);
  assert(await p.getByRole('button',{name:'Install v0.20.1 & restart',exact:true}).isDisabled(),'release replacement is blocked while building');
  assert.equal((await calls(p,'Build')).length,1);
  assert.deepEqual((await calls(p,'Build'))[0].args,['/home/alex/projects/hivemind']);
  assert.equal(await p.getByRole('dialog').locator('input').count(),0);
  await p.screenshot({path:'/tmp/hivemind-rebuild-progress.png'});
  // Long output follows the tail until the user scrolls up; appended output does not move their position.
  await p.evaluate(()=>window.build.log+=Array.from({length:100},(_,i)=>'Compiling package '+i+'\n').join(''));
  const output=p.getByRole('region',{name:'Build output'});
  await p.waitForFunction(()=>{const el=document.querySelector('pre');return el.scrollTop>0 && el.textContent.includes('package 99');});
  await output.evaluate(el=>el.scrollTop=0);
  await p.getByRole('button',{name:'Follow output',exact:true}).waitFor();
  await p.evaluate(()=>window.build.log+='New compiler output\n');
  await p.waitForFunction(()=>document.querySelector('pre').textContent.includes('New compiler output'));
  assert.equal(await output.evaluate(el=>el.scrollTop),0);
  await click(p,'Follow output');
  await p.waitForFunction(()=>{const el=document.querySelector('pre');return el.scrollHeight-el.scrollTop-el.clientHeight<2;});
  await click(p,'Copy log');
  assert.match(await p.evaluate(()=>window.clipboard),/New compiler output/);
  await complete(p);
  await p.getByRole('button',{name:'Keep open',exact:true}).waitFor();
  assert.equal((await calls(p,'Restart')).length,0);
  await click(p,'Keep open');
  await p.waitForTimeout(4500);
  assert.equal((await calls(p,'Restart')).length,0);
  await p.evaluate(()=>window.restartError='Wait for Hivemind agent jobs to finish.');
  await click(p,'Reload now');
  await p.getByText('Wait for Hivemind agent jobs to finish.',{exact:true}).waitFor();
  await p.evaluate(()=>window.restartError='');
  await click(p,'Reload now');
  await p.getByRole('heading',{name:'Reloading Hivemind…'}).waitFor();
  assert.equal((await calls(p,'Restart')).length,2);
  await p.close();

  p=await open();await click(p,'Rebuild & reload');await p.getByRole('heading',{name:'Building your changes'}).waitFor();
  await complete(p);
  await p.getByRole('button',{name:'Keep open',exact:true}).waitFor();
  assert.equal((await calls(p,'Restart')).length,0);
  await p.waitForFunction(()=>window.calls.filter(c=>c.method==='Restart').length===1);
  await p.waitForTimeout(700);
  assert.equal((await calls(p,'Restart')).length,1);
  await p.close();

  p=await open();await click(p,'Rebuild & reload');await p.getByRole('heading',{name:'Building your changes'}).waitFor();
  await p.evaluate(()=>window.build={...window.build,phase:'failed',error:'Compiler returned exit status 2',finishedAt:Date.now(),log:window.build.log+'\nBuild failed: exit status 2\n'});
  await p.getByRole('heading',{name:'Build failed',exact:true}).waitFor();
  await p.setViewportSize({width:375,height:812});
  assert.equal(await p.evaluate(()=>document.documentElement.scrollWidth),375);
  await p.screenshot({path:'/tmp/hivemind-rebuild-failed-mobile.png'});
  assert.equal((await calls(p,'Restart')).length,0);
  await click(p,'Retry build');await p.getByRole('heading',{name:'Building your changes'}).waitFor();
  await click(p,'Cancel build');await p.getByRole('heading',{name:'Build cancelled',exact:true}).waitFor();
  assert.match(await p.getByRole('region',{name:'Build output'}).textContent(),/Build cancelled/);
  await p.close();

  p=await open('building');await click(p,'Rebuild & reload');await p.getByRole('heading',{name:'Building your changes'}).waitFor();
  assert.equal((await calls(p,'Build')).length,0);
  await complete(p);await p.getByRole('button',{name:'Keep open',exact:true}).waitFor();
  await p.evaluate(()=>window.rebuildFixture.drafts.set('draft',{doc:{},text:'unsaved'}));
  await p.getByRole('button',{name:'Keep open',exact:true}).waitFor({state:'detached'});
  assert.equal(await p.getByRole('button',{name:'Reload now',exact:true}).isDisabled(),true);
  await p.waitForTimeout(4500);
  assert.equal((await calls(p,'Restart')).length,0);
  await p.close();
  p=await open();await click(p,'Rebuild & reload');await p.getByRole('heading',{name:'Building your changes'}).waitFor();
  await p.setViewportSize({width:1680,height:1000});await p.screenshot({path:'/tmp/hivemind-rebuild-wide.png'});
  await complete(p);await p.getByRole('button',{name:'Keep open',exact:true}).waitFor();
  await click(p,'Force restart…');await p.getByRole('region',{name:'Force restart confirmation'}).waitFor();
  await p.waitForTimeout(4500);assert.equal((await calls(p,'Restart')).length,0,'review pauses automatic restart');
  assert.equal((await calls(p,'CloseRestartTerminals')).length,0);
  await p.getByRole('region',{name:'Force restart confirmation'}).scrollIntoViewIfNeeded();await p.screenshot({path:'/tmp/hivemind-rebuild-force.png'});
  await click(p,'Close 1 terminal & restart');await p.getByRole('heading',{name:'Reloading Hivemind…'}).waitFor();
  assert.equal((await calls(p,'CloseRestartTerminals')).length,1);assert.equal((await calls(p,'Restart')).length,1);
  await p.close();
  assert.deepEqual(errors,[]);
  console.log('PASS: immediate default build, stages, live output, scroll preservation, copy, countdown/pause, reload guards/retry, cancellation, failure, narrow layout, existing build, unsaved work.');
} finally {await browser.close();}
