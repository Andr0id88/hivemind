// Fake RPC component test: never starts a backend or agent. Point
// PLAYWRIGHT_MODULE and CHROMIUM at existing local browser test installations.
import {createServer} from 'vite';
import {svelte} from '@sveltejs/vite-plugin-svelte';
import {mkdir} from 'node:fs/promises';
import assert from 'node:assert/strict';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const output=process.env.RECOVERY_SCREENSHOTS||'/tmp/hivemind-65-screenshots';
await mkdir(output,{recursive:true});
const mock=`
let state={revision:'1',saved:'2026-11-02T10:30:00Z',ui:{project:'/projects/hivemind',active:'workspace',tabs:['workspace']},problem:'',invalid:false,decided:false,items:[
{id:'live',kind:'codex',title:'Hivemind implementation',dir:'/projects/hivemind',conversation:'0199aaaa-saved-conversation',pane:'%1',window:0,index:0,status:'Running in tmux · reattach',available:true},
{id:'saved',kind:'claude',title:'Saved planning conversation',dir:'/projects/documentation',conversation:'saved-session-123',window:0,index:0,status:'Saved conversation · resume in a new process',available:true},
{id:'oc',kind:'opencode',title:'Local model conversation',dir:'/projects/atlas',conversation:'ses_fixture123',window:4,index:0,status:'Saved conversation · resume in a new process',available:true},
{id:'missing',kind:'copilot',title:'Unavailable repository',dir:'/projects/archived/a-very-long-repository-name-that-must-wrap-at-narrow-width',conversation:'copilot-session-456',pane:'%4',window:1,index:1,status:'Repository folder unavailable · restore the folder and retry',available:false},
{id:'interrupted',kind:'interrupted',title:'Development server',dir:'/projects/hivemind',conversation:'',pane:'%5',window:2,index:0,status:'Interrupted process · cannot be restored',available:false},
{id:'agy-fail',kind:'gemini',title:'Gemini offline',dir:'/projects/offline',conversation:'',window:0,index:0,status:'Conversation ID not known for certain · Hivemind does not guess it',available:false,continueLatest:'Continue the latest Gemini conversation in this folder'},
{id:'agy',kind:'gemini',title:'Gemini research',dir:'/projects/research',conversation:'',pane:'%6',window:3,index:0,status:'Conversation ID not known for certain · Hivemind does not guess it',available:false,continueLatest:'Continue the latest Gemini conversation in this folder'}]};
window.recoveryCalls=[];
const scenario=new URLSearchParams(location.search).get('retry');
if (scenario) {
 state.items=[];
 state.decided=scenario==='current';
 if (scenario==='tmux') state.problem='Cannot inspect terminal server';
}
export const errText=e=>String(e);
export function service(name){return async(method,...args)=>{
 window.recoveryCalls.push({name,method,args});
 if(name==='SettingsService'){
  if(method==='Schema')return [];
  if(method==='All')return {values:{'startup.recovery':{value:new URLSearchParams(location.search).has('auto')?'automatic':new URLSearchParams(location.search).has('fresh')?'fresh':'ask',source:'ui'}},problems:[],path:''};
  return null;
 }
 if(name==='RecoveryService'){
  if(method==='State')return structuredClone(state);
  if(method==='Current'){
    if(window.recoveryCalls.filter(c=>c.method==='Current').length===1)throw new Error('Workspace tabs unavailable');
    return {state: structuredClone(state), tabs:[], ui:state.ui};
  }
  if(method==='Fresh'){state.decided=true;state.revision+='x';return structuredClone(state);}
  if(method==='Remove'){state.items=state.items.filter(i=>i.id!==args[0]);state.revision+='x';return structuredClone(state);}
  if(method==='ContinueLatest'){if(args[0]==='agy-fail')throw new Error('Agent unavailable · install or restore it on PATH, then retry');state.items=state.items.filter(i=>i.id!==args[0]);state.decided=true;state.revision+='x';return {state:structuredClone(state),tabs:[],ui:state.ui};}
  if(method==='Resume'){state.items=state.items.filter(i=>!args[0].includes(i.id)||!i.available);state.decided=true;state.revision+='x';return {state:structuredClone(state),tabs:[],ui:state.ui};}
  return null;
 }
 return [];
};}`;
const server=await createServer({configFile:false,root:process.cwd(),server:{host:'127.0.0.1',port:0},plugins:[
{name:'recovery-fixture',enforce:'pre',resolveId(id){if(id==='@wailsio/runtime')return '\0runtime-fixture';if(id==='/recovery-entry.js')return '\0recovery-entry';},
 load(id){if(id==='\0runtime-fixture')return 'export const Events={On:()=>()=>{}};';if(id==='\0recovery-entry')return `import {mount} from 'svelte';import Recovery from '/src/lib/WorkspaceRecovery.svelte';import '/src/styles/tokens.css';import '/src/styles/popups.css';import '/src/app.css';mount(Recovery,{target:document.getElementById('app')});`;},
 transform(code,id){if(id.endsWith('/lib/api/rpc.ts'))return mock;},
 configureServer(s){s.middlewares.use((req,res,next)=>{if(req.url?.split('?')[0]!=='/recovery-test')return next();res.setHeader('Content-Type','text/html');res.end('<html><head><meta name="viewport" content="width=device-width, initial-scale=1"></head><body><main tabindex="-1">Workspace fixture</main><div id="app"></div><script type="module" src="/recovery-entry.js"></script></body></html>');});}
},svelte()]});
await server.listen();
const port=server.httpServer.address().port;
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN || process.env.CHROMIUM,headless:true,args:['--no-sandbox']});
try{
 const choices=await browser.newPage();
 choices.setDefaultTimeout(5000);
 await choices.goto(`http://127.0.0.1:${port}/recovery-test`);
 const live=choices.getByRole('checkbox',{name:/Hivemind implementation/});
 await live.uncheck();
 await choices.getByRole('button',{name:'Remove Development server from recovery'}).press('Enter');
 await choices.getByText('Development server',{exact:true}).waitFor({state:'detached'});
 const reselected=await live.isChecked();
 await choices.getByRole('button',{name:/recovery settings/i}).press('Enter');
 await choices.getByRole('dialog').waitFor({state:'hidden'});
 const deferred=await choices.evaluate(()=>window.recoveryCalls.map(c=>c.method));
 assert.equal(reselected,false,'removing a different entry must preserve unchecked items');
 assert.equal(deferred.filter(m=>m==='Fresh').length,1,'opening settings at startup must defer recovery and enable capture');
 assert(!deferred.some(m=>['Resume','Open','ContinueLatest'].includes(m)));
 await choices.waitForFunction(()=>window.recoveryCalls.some(c=>c.method==='Remember'));
 await choices.close();
 for(const scenario of ['tmux','current']){
  const retry=await browser.newPage();
  retry.setDefaultTimeout(7000);
  await retry.goto(`http://127.0.0.1:${port}/recovery-test?retry=${scenario}`);
  const problem=retry.getByText(scenario==='tmux'?/Cannot inspect terminal server/:/Workspace tabs unavailable/).first();
  await problem.waitFor();
  assert.equal(await retry.getByText('No sessions waiting for recovery.').count(),0,'unknown state is not empty');
  if(scenario==='current'){
    await retry.getByRole('button',{name:'Refresh'}).press('Enter');
    await problem.waitFor({state:'hidden'});
    await retry.getByText('No sessions waiting for recovery.').waitFor();
    const calls=await retry.evaluate(()=>window.recoveryCalls.map(c=>c.method));
    assert.equal(calls.filter(m=>m==='Current').length,2,'retry reads the tabs, not just the snapshot');
    assert(!calls.some(m=>['Resume','Fresh','Open','Send','Paste'].includes(m)));
  }
  await retry.close();
 }
 for(const [name,width,height,scale] of [['normal',1440,1000,1],['narrow',375,812,1],['large-text',375,812,1.6],['landscape',812,375,1]]){
  const page=await browser.newPage({viewport:{width,height},reducedMotion:'reduce'});
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  await page.goto(`http://127.0.0.1:${port}/recovery-test`);
  await page.getByRole('dialog').waitFor();
  await page.evaluate(s=>document.documentElement.style.setProperty('--ui-scale',s),String(scale));
  await page.screenshot({path:`${output}/${name}.png`,fullPage:true});
  assert.equal(await page.getByRole('dialog').evaluate(el=>el.scrollWidth>el.clientWidth+1),false,`${name}: horizontal overflow`);
  const controls=page.getByRole('dialog').locator('button:enabled,input:enabled');
  await controls.first().focus();await page.keyboard.press('Shift+Tab');
  assert.equal(await controls.last().evaluate(el=>document.activeElement===el),true);
  await page.keyboard.press('Tab');assert.equal(await controls.first().evaluate(el=>document.activeElement===el),true);
  await page.locator('.choice input:enabled').first().focus();await page.keyboard.press('Space');
  await page.getByRole('button',{name:'Resume last workspace',exact:true}).click();
  const calls=await page.evaluate(()=>window.recoveryCalls);
  assert.deepEqual(calls.find(c=>c.method==='Resume').args[0],['saved','oc']);
  // Continuing the latest Gemini conversation is its own explicit,
  // keyboard-reachable action: never part of Resume.
  assert.equal(calls.some(c=>c.method==='ContinueLatest'),false);
  assert.equal(await page.locator('.choice input[value="agy"]').isDisabled(),true);
  const failing=page.getByRole('button',{name:'Continue the latest Gemini conversation in this folder: Gemini offline',exact:true});
  await failing.focus();await page.keyboard.press('Enter');
  await page.getByRole('alert').filter({hasText:'Agent unavailable'}).first().waitFor();
  await page.waitForFunction(()=>document.activeElement?.getAttribute('aria-label')?.endsWith(': Gemini offline'));
  const cont=page.getByRole('button',{name:'Continue the latest Gemini conversation in this folder: Gemini research',exact:true});
  await cont.focus();await page.keyboard.press('Enter');
  await page.getByText('Gemini research',{exact:true}).waitFor({state:'detached'});
  const after=await page.evaluate(()=>window.recoveryCalls.filter(c=>c.method==='ContinueLatest').map(c=>c.args[0]));
  assert.deepEqual(after,['agy-fail','agy']);
  await page.waitForFunction(()=>document.activeElement&&document.activeElement!==document.body&&!!document.activeElement.closest('[role=dialog]'));
  await page.getByRole('button',{name:'Retry Unavailable repository',exact:true}).click();
  await page.getByRole('button',{name:'Remove Development server from recovery',exact:true}).click();
  assert.equal(await page.getByText('Development server',{exact:true}).count(),0);
  await page.keyboard.press('Escape');await page.getByRole('dialog').waitFor({state:'detached'});
  assert.deepEqual(errors,[],`${name}: browser errors`);await page.close();
 }
 const page=await browser.newPage();await page.goto(`http://127.0.0.1:${port}/recovery-test?auto`);
 await page.getByRole('dialog',{name:'Workspace recovery',exact:true}).waitFor();
 const calls=await page.evaluate(()=>window.recoveryCalls);
 assert.deepEqual(calls.find(c=>c.method==='Resume').args[0],['live','saved','oc']);
 assert.equal(calls.some(c=>['Send','Paste','Open'].includes(c.method)),false);
 await page.close();
 const fresh=await browser.newPage();await fresh.goto(`http://127.0.0.1:${port}/recovery-test?fresh`);
 await fresh.waitForFunction(()=>window.recoveryCalls.some(c=>c.method==='Fresh'));
 assert.equal(await fresh.getByRole('dialog').count(),0);
 assert.equal(await fresh.evaluate(()=>window.recoveryCalls.some(c=>c.method==='Resume')),false);
 await fresh.close();
 console.log('Recovery browser checks passed: normal, narrow, large text, landscape, keyboard selection/focus, explicit continue-latest with error and focus, retry/remove, automatic opt-in.');
}finally{await browser.close();await server.close();}
