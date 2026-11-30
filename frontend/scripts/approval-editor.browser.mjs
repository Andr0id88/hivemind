// Actual Approvals and ApprovalEditor components, synthetic RPC only.
// No policy files, agents, shells or evaluator processes are used here.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
import {selectOption} from './select-driver.mjs';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const out=process.env.APPROVAL_EDITOR_REVIEW_DIR||'/tmp/hivemind-approval-editor';await fs.mkdir(out,{recursive:true});
const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});await server.listen();
const base=`http://127.0.0.1:${server.httpServer.address().port}`;
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1240,height:1050}});page.setDefaultTimeout(12000);
const project='/fixture/project',path=project+'/.claude/settings.local.json',globalPath='/fixture/home/.claude/settings.json',codexPath=project+'/.codex/rules/default.rules',copilotPath='/fixture/home/.copilot/permissions-config.json';
const source=(agent,path,scope,text='{}')=>({agent,path,scope,text,revision:'revision-1',rules:[],context:[],format:agent,status:'readable',message:'Configured rules only.',reload:agent==='codex'?'Start a new Codex session to load these rules.':'Confirm changes in a new agent session.'});
const sources=[source('claude',path,'project'),source('claude',globalPath,'global'),source('codex',codexPath,'project','prefix_rule(pattern=["git", "status"], decision="allow")\n'),source('copilot',copilotPath,'project locations','{"locations":{}}'),source('claude','/fixture/managed.json','managed')];
let failure='',nextID=0;const plans=new Map(),backups=[],calls=[],errors=[];
function editView(s){return {source:structuredClone(s),location:s.agent==='copilot'?project:'',rules:s.rules,editable:!s.text.startsWith('future_rule'),reason:'Unsupported policy expression.',global:s.scope==='global',stopCopilot:s.agent==='copilot'};}
page.on('pageerror',e=>errors.push(e.message));
await page.route(base+'/',r=>r.fulfill({contentType:'text/html',body:`<html><body><main tabindex="-1" style="padding:24px;max-width:100%;height:100vh;overflow:auto;container-type:inline-size"><div id="app"></div></main><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js';import Approvals from '/src/lib/Approvals.svelte';import {nav} from '/src/lib/nav.svelte.ts';import '/src/styles/tokens.css';import '/src/app.css';nav.approvalsScope=${JSON.stringify(project)};import {hasRestartBlockers} from '/src/lib/restart-blockers.svelte.ts';window.restartBlocked=hasRestartBlockers;mount(Approvals,{target:document.getElementById('app')});</script></body></html>`}));
await page.route('**/wails/custom.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
await page.route('**/wails/runtime',async r=>{
 const body=r.request().postDataJSON(),method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.',''),args=body.args?.args||[];calls.push({method,args});let result=null;
 const fail=async text=>r.fulfill({status:500,contentType:'text/plain',body:text});
 switch(method){
 case 'SessionsService.Directories':result=[project];break;
 case 'ApprovalsService.Inspect':result={scope:args[0],checked:new Date().toISOString(),sources,limitations:[]};break;
 case 'ApprovalsService.OpenEditor':result=editView(sources.find(s=>s.path===args[2])??sources.find(s=>s.agent===args[1]));break;
 case 'ApprovalsService.EditHistory':result=backups.filter(b=>b.path===args[2]);break;
 case 'ApprovalsService.ReviewEdit':{
  const s=sources.find(s=>s.path===args[2]),op=args[4];if(args[3]!==s.revision)return fail('policy changed since editing; reopen and compare your changes');
  const after=op.kind==='remove'?'{}':JSON.stringify({permissions:{[op.decision]:[op.pattern]},preserved:true});
  result={id:'review-'+(++nextID),view:editView(s),before:s.text,after,removeFile:false,diff:{lines:[{op:'-',text:s.text},{op:'+',text:after}],added:1,removed:1,same:false,tooLong:false},created:new Date().toISOString()};plans.set(result.id,structuredClone(result));break;
 }
 case 'ApprovalsService.ReviewRestore':{
  const s=sources.find(s=>s.path===args[2]);result={id:'restore-'+(++nextID),view:editView(s),before:s.text,after:'{}',removeFile:false,diff:{lines:[{op:'-',text:s.text},{op:'+',text:'{}'}],added:1,removed:1,same:false,tooLong:false},created:new Date().toISOString()};plans.set(result.id,structuredClone(result));break;
 }
 case 'ApprovalsService.ApplyEdit':{
  const p=plans.get(args[0]),s=sources.find(s=>s.path===p.view.source.path);if(failure)return fail(failure);
  assert(!p.view.global||args[1]);assert(!p.view.stopCopilot||args[2]);assert.equal(args.length,3,'Apply receives review identity and acknowledgements only');
  backups.push({id:'backup-'+nextID,path:s.path,scope:s.scope,agent:s.agent,existed:true,created:new Date().toISOString()});s.text=p.after;s.revision='revision-'+(++nextID);s.rules=[];result=editView(s);break;
 }
 case 'ApprovalsService.CheckCommand':result={source:args[1],preview:!!args[3],output:'{"decision":"prompt","matchedRules":[]}',limitations:'Only selected source; sample arguments were not executed.'};break;
 case 'SettingsService.All':result={values:{},problems:[],path:'/fixture/config.toml'};break;
 case 'SettingsService.Schema':result=[];break;
 case 'UserConfigService.Get':result={keys:{},path:'/fixture/config.toml'};break;
 }
 await r.fulfill({contentType:'application/json',body:JSON.stringify(result)});
});
const openSource=async p=>{const button=page.getByRole('article').filter({has:page.locator('.path',{hasText:p})}).getByRole('button',{name:'Edit command rules'});await button.focus();await page.keyboard.press('Enter');await page.getByRole('dialog').getByLabel('Command pattern',{exact:true}).waitFor();};
const close=async()=>{await page.getByRole('dialog').getByRole('button',{name:'Close',exact:true}).click();const discard=page.getByRole('button',{name:'Discard draft and close'});if(await discard.count())await discard.click();await page.getByRole('dialog').waitFor({state:'hidden'});};
try{
 await page.goto(base+'/');await page.getByRole('heading',{name:'Approvals',exact:true}).waitFor();
 assert.equal(await page.getByRole('article',{name:'Claude Code /fixture/managed.json'}).getByRole('button').count(),0);
 await openSource(path);let dialog=page.getByRole('dialog');
 await dialog.getByLabel('Command pattern',{exact:true}).fill('Bash(retained draft)');await dialog.getByRole('button',{name:'Close',exact:true}).click();await dialog.getByRole('button',{name:'Keep draft and close'}).click();await page.getByRole('dialog').waitFor({state:'hidden'});assert(await page.evaluate(()=>window.restartBlocked()));await page.getByRole('button',{name:/Resume claude draft/}).click();await page.getByRole('dialog').waitFor();assert.equal(await page.getByRole('dialog').getByLabel('Command pattern',{exact:true}).inputValue(),'Bash(retained draft)');
 await dialog.getByLabel('Command pattern',{exact:true}).fill('Bash(npm test)');await dialog.locator('summary').filter({hasText:'Project presets'}).click();await dialog.getByRole('button',{name:'Build: npm run build'}).click();await dialog.getByRole('button',{name:'Keep current draft'}).click();assert.equal(await dialog.getByLabel('Command pattern',{exact:true}).inputValue(),'Bash(npm test)');await dialog.getByRole('button',{name:'Review changes',exact:true}).focus();await page.keyboard.press('Enter');
 await dialog.getByRole('heading',{name:'Review changes',exact:true}).waitFor();assert.equal(calls.filter(c=>c.method==='ApprovalsService.ApplyEdit').length,0);
 assert(await dialog.locator('.add').count()>0);assert(await dialog.locator('.del').count()>0);
 await page.screenshot({path:out+'/review.png',fullPage:true});
 failure='policy changed after review; no changes were applied';await dialog.getByRole('button',{name:'Apply reviewed changes'}).click();await dialog.getByText(failure,{exact:true}).waitFor();
 assert.equal(sources[0].text,'{}');await dialog.getByRole('button',{name:'Back to edit'}).click();assert.equal(await dialog.getByLabel('Command pattern',{exact:true}).inputValue(),'Bash(npm test)');
 await dialog.getByRole('button',{name:'Reopen source, keep draft'}).click();assert.equal(await dialog.getByLabel('Command pattern',{exact:true}).inputValue(),'Bash(npm test)');
 await dialog.getByRole('button',{name:'Review changes',exact:true}).click();failure='permission denied; recovery copy available';await dialog.getByRole('button',{name:'Apply reviewed changes'}).click();await dialog.getByText(failure,{exact:true}).waitFor();assert.equal(sources[0].text,'{}');
 failure='';await dialog.getByRole('button',{name:'Apply reviewed changes'}).click();await dialog.getByText('Saved approval source.',{exact:false}).waitFor();assert.match(sources[0].text,/Bash\(npm test\)/);
 await dialog.locator('summary').filter({hasText:'Recovery copies'}).click();await dialog.getByRole('button',{name:'Review restore'}).click();await dialog.getByRole('button',{name:'Apply reviewed changes'}).click();await dialog.getByText('Saved approval source.',{exact:false}).waitFor();assert.equal(sources[0].text,'{}');await close();
 await openSource(globalPath);dialog=page.getByRole('dialog');await dialog.getByLabel('Command pattern',{exact:true}).fill('Bash(git status)');await dialog.getByRole('button',{name:'Review changes',exact:true}).click();assert(await dialog.getByRole('button',{name:'Apply reviewed changes'}).isDisabled());await dialog.getByRole('checkbox',{name:'I understand this personal policy affects all projects.'}).check();assert(await dialog.getByRole('button',{name:'Apply reviewed changes'}).isEnabled());await close();
 await openSource(copilotPath);dialog=page.getByRole('dialog');await dialog.getByRole('combobox',{name:'Decision',exact:true}).click();assert.equal(await dialog.getByRole('option').count(),1);await page.keyboard.press('Escape');await dialog.getByLabel('Command pattern',{exact:true}).fill('npm test');await dialog.getByRole('button',{name:'Review changes',exact:true}).click();assert(await dialog.getByRole('button',{name:'Apply reviewed changes'}).isDisabled());await dialog.getByRole('checkbox',{name:'I stopped Copilot sessions using this configuration.'}).check();assert(await dialog.getByRole('button',{name:'Apply reviewed changes'}).isEnabled());await close();
 await openSource(codexPath);dialog=page.getByRole('dialog');await dialog.locator('summary').filter({hasText:'Check a sample command'}).click();await dialog.getByLabel('Command arguments (JSON array)').fill('["sh","-c","touch never-run"]');await dialog.getByRole('button',{name:'Check command',exact:true}).click();await dialog.getByLabel('Native evaluator result').waitFor();assert.deepEqual(calls.findLast(c=>c.method==='ApprovalsService.CheckCommand').args[4],['sh','-c','touch never-run']);
 await dialog.locator('summary').filter({hasText:'Project presets'}).click();await dialog.getByRole('button',{name:'Test: npm test'}).click();assert.equal(await dialog.getByLabel('Command pattern',{exact:true}).inputValue(),'["npm","test"]');
 for(const [width,scale] of [[390,1],[390,1.6],[1200,1]]){await page.setViewportSize({width,height:1000});await page.evaluate(scale=>document.documentElement.style.setProperty('--ui-scale',String(scale)),scale);await page.keyboard.press('Tab');await dialog.getByLabel('Command pattern',{exact:true}).focus();await page.screenshot({path:`${out}/editor-${width}-${scale}.png`,fullPage:true});assert(await dialog.getByLabel('Command pattern',{exact:true}).evaluate(e=>{const r=e.getBoundingClientRect();return r.top>=0&&r.bottom<=innerHeight}));assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));}
 await page.keyboard.press('Escape');await dialog.getByRole('button',{name:'Keep editing'}).waitFor();await dialog.getByRole('button',{name:'Keep editing'}).click();await close();
 sources[2].text='future_rule(command="git")';await page.getByRole('button',{name:'Refresh',exact:true}).click();await page.getByRole('article').filter({has:page.locator('.path',{hasText:codexPath})}).getByRole('button',{name:'Edit command rules'}).click();await page.getByText('Unsupported policy expression. This source remains read-only.',{exact:true}).waitFor();assert.equal(await page.getByRole('dialog').getByRole('button',{name:'Review changes',exact:true}).count(),0);await close();
 assert(!(await page.evaluate(()=>window.restartBlocked())));assert.deepEqual(errors,[]);assert(!calls.some(c=>/TerminalService|RunChecks|TaskService|Start/.test(c.method)));
 console.log('PASS keyboard edit/review/apply, immutable apply identity, stale/denied writes, keep draft, restore, global/Copilot acknowledgements, native evaluator boundary, presets, readonly, narrow 160% '+out);
}finally{await browser.close();await server.close();}
