// Actual TaskDetail/TaskChecks with synthetic RPC only. No shell command runs.
import assert from 'node:assert/strict';import fs from 'node:fs/promises';import {fileURLToPath} from 'node:url';import {createServer} from 'vite';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');const out=process.env.TASK_CHECK_REVIEW_DIR||'/tmp/hivemind-task-checks';await fs.mkdir(out,{recursive:true});
const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});await server.listen();const base=`http://127.0.0.1:${server.httpServer.address().port}`;
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});const page=await browser.newPage({viewport:{width:1200,height:1000}});page.setDefaultTimeout(12000);
const task={id:'fixture',title:'Verify exact revision',prompt:'Synthetic test task',agent:'claude',repo:'/fixture/repo',base:'main',branch:'hive/fixture',baseCommit:'base1',worktree:'/fixture/task',created:new Date().toISOString(),state:'open',live:'stopped',why:'',activity:''};
let view={command:'make test',ready:false,reason:'No required check has been run for this task',history:[]},next='passed',calls=[],errors=[],release;
page.on('pageerror',e=>errors.push(e.message));
await page.addInitScript(()=>{window.feedbackStarts=[];const original=Element.prototype.animate;Element.prototype.animate=function(...args){const a=original.apply(this,args);queueMicrotask(()=>{if(a.id==='hivemind-feedback-completion')window.feedbackStarts.push(a.id);});return a;};});
await page.route(base+'/',r=>r.fulfill({contentType:'text/html',body:`<html><body><main tabindex="-1"><div id="app"></div></main><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js';import TaskDetail from '/src/lib/TaskDetail.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(TaskDetail,{target:document.getElementById('app'),props:{task:${JSON.stringify(task)},now:Date.now(),onchanged:()=>{},onnote:()=>{}}});</script></body></html>`}));
await page.route('**/wails/custom.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
await page.route('**/wails/runtime',async route=>{
 const body=route.request().postDataJSON(),method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.','');calls.push(method);let result=null;
 switch(method){
 case 'TaskService.Diff':result={tip:'head1',commits:['head1 Fixture change'],files:['fixture.go'],untracked:[],dirty:false,patch:'+fixture',truncated:false};break;
 case 'TaskService.Checks':result=view;break;
 case 'TaskService.RunChecks':{
  const r={id:String(Date.now()),command:'make test',directory:'/fixture/task',snapshot:{head:'head1',base:'base1',fingerprint:'fixture-fingerprint'},started:new Date().toISOString(),status:'running',exit:-1,output:'',truncated:false};view={...view,ready:false,reason:'Required check running',latest:r,history:[r,...view.history]};
  if(next==='cancelled')await new Promise(resolve=>release=resolve);else await new Promise(resolve=>setTimeout(resolve,350));
  r.status=next;r.ended=new Date().toISOString();r.exit=next==='passed'?0:next==='failed'?7:-1;r.output=next==='passed'?'Fixture suite: 8 passed':'Fixture failure output';view={...view,ready:next==='passed',reason:next==='passed'?'Required command passed for the current task and base revisions':'Required check '+next};break;
 }
 case 'TaskService.CancelChecks':release?.();break;
 case 'ReviewService.ReviewerFor':result={agent:'codex',why:'Synthetic reviewer'};break;
 case 'ReviewService.ForTask':result=[];break;
 case 'SettingsService.All':result={values:{},problems:[],path:'/fixture/config.toml'};break;
 case 'SettingsService.Schema':result=[];break;
 case 'UserConfigService.Get':result={keys:{},path:'/fixture/config.toml'};break;
 }
 await route.fulfill({contentType:'application/json',body:JSON.stringify(result)});
});
try{
 await page.goto(base+'/');const merge=page.getByRole('button',{name:'Merge into main',exact:true});await page.getByText('Merge blocked:',{exact:false}).waitFor();assert(await merge.isDisabled());assert(!calls.includes('TaskService.RunChecks'));
 await page.getByRole('button',{name:'Checks',exact:true}).click();await page.getByRole('button',{name:'Run checks',exact:true}).waitFor();await page.screenshot({path:`${out}/missing.png`,fullPage:true});
 await page.getByRole('button',{name:'Run checks',exact:true}).focus();await page.keyboard.press('Enter');await page.getByText('Fixture suite: 8 passed',{exact:true}).waitFor();assert(await merge.isEnabled());await page.waitForFunction(()=>window.feedbackStarts.length===1);assert.equal(calls.filter(x=>x==='TaskService.RunChecks').length,1);await page.screenshot({path:`${out}/passed.png`,fullPage:true});
 view={...view,ready:false,reason:'Code, index or base changed since the check passed; run checks again'};await page.getByRole('button',{name:'Refresh evidence',exact:true}).click();await page.getByText(view.reason,{exact:true}).waitFor();assert(await merge.isDisabled());assert.equal(await page.locator('[data-feedback-edge]').count(),0,'stale evidence cancels success feedback');
 next='failed';await page.getByRole('button',{name:'Run checks',exact:true}).click();await page.getByText('Required check failed',{exact:true}).waitFor();assert(await merge.isDisabled());await page.setViewportSize({width:600,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));await page.screenshot({path:`${out}/failed-narrow160.png`,fullPage:true});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
 next='cancelled';await page.getByRole('button',{name:'Run checks',exact:true}).click();await page.getByRole('button',{name:'Cancel checks',exact:true}).click();await page.getByText('Required check cancelled',{exact:true}).waitFor();assert(await merge.isDisabled());
 assert(!calls.some(x=>/TaskService.(Merge|Start)|TerminalService.(Send|Open|Place)/.test(x)));assert.equal(await page.evaluate(()=>window.feedbackStarts.length),1,'failed/cancelled checks never animate success');assert.deepEqual(errors,[]);console.log('PASS missing, explicit run, exact pass, stale, failed, cancellation, no launch/merge, narrow 160% '+out);
}finally{await browser.close();await server.close();}
