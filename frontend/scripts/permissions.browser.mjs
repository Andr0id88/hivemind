import {selectOption, selectValue} from './select-driver.mjs';
// Actual new/resume controls and synthetic RPC only. No agents or tmux run.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
import {svelte} from '@sveltejs/vite-plugin-svelte';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const output=process.env.PERMISSION_REVIEW_DIR||'/tmp/hivemind-permissions';await fs.mkdir(output,{recursive:true});
const vite=await createServer({configFile:false,plugins:[svelte()],root:fileURLToPath(new URL('../',import.meta.url)),cacheDir:'/tmp/vite-permissions',optimizeDeps:{include:['svelte']},server:{watch:null,host:'127.0.0.1',port:9261,strictPort:true},clearScreen:false});await vite.listen();
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN,headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1440,height:1100},reducedMotion:'reduce'});page.setDefaultTimeout(12000);
const errors=[],calls=[];page.on('pageerror',e=>errors.push(e.stack||e.message));
let saved='configured',managed=false,unsupported=false,fail=false;
const project='/fixture/project',now=new Date().toISOString();
await page.route('http://127.0.0.1:9261/',r=>r.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import {mount} from '/@fs/tmp/vite-permissions/deps/svelte.js';import App from '/scripts/fixtures/permissions.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(App,{target:document.getElementById('app')});</script></body></html>`}));
await page.route('**/src/lib/api/rpc.ts*',r=>r.fulfill({contentType:'text/javascript',body:`export const errText=e=>e.message;export const service=name=>async(method,...args)=>{const r=await fetch('/fixture-rpc',{method:'POST',body:JSON.stringify({name,method,args})});const v=await r.json();if(!r.ok)throw new Error(v.error);return v;};`}));
await page.route('**/fixture-rpc',async route=>{
 const {name,method,args}=route.request().postDataJSON();calls.push({name,method,args});let value=null,status=200;
 try{switch(name+'.'+method){
 case 'SettingsService.All':value={values:Object.fromEntries(Object.entries({'defaults.agent':'codex','defaults.codex_permissions':saved,'ui.motion':'reduce','ui.scale':1}).map(([k,value])=>[k,{value,source:'ui'}])),problems:[],path:'/fixture/hivemind.toml'};break;
 case 'SettingsService.Set':if(args[0]==='defaults.codex_permissions')saved=args[1];break;
 case 'SettingsService.Schema':case 'SessionsService.ProjectFavourites':case 'TerminalService.List':case 'InboxService.Get':case 'TaskService.List':case 'SessionsService.Files':value=[];break;
 case 'BoardService.Get':value={items:[],paused:true};break;
 case 'SessionsService.Directories':value=[project];break;
 case 'SessionsService.Get':value={agent:'codex',id:'fixture-session',project,title:'Fixture conversation',first:now,last:now,prompts:1,promptList:[{at:now,text:'Fixture prompt'}],resume:'codex resume fixture-session'};break;
 case 'ModelService.Choices':value={current:{model:'fixture-model',source:'fixture'},models:[]};break;
 case 'TerminalService.Output':value={chunks:[],last:0};break;
 case 'TerminalService.OpenWorkspace':value={id:'fixture-workspace',title:'Workspace',dir:project};break;
 case 'TerminalService.Open':value={id:'fixture-tab',title:'Codex',dir:project};break;
 case 'TerminalService.PermissionPreview':{
  if(fail)throw Error('Fixture permission read failed');
  const [dir,requested]=args,mode=requested||saved,reviewer=mode==='automatic'?'auto_review':mode==='ask'?'user':dir.includes('other')?'user':'auto_review';
  const error=mode==='automatic'&&managed?'Automatic review conflicts with allowed_approvals_reviewers in /fixture/requirements.toml':mode!=='configured'&&unsupported?'This Codex CLI does not advertise the required permission flags':'';
  value={mode,source:requested?'This session':'Saved Hivemind preference',error,capability:{version:'codex-cli fixture',supported:!unsupported,problem:unsupported?'Unsupported fixture CLI':''},fields:[
   {key:'reviewer',label:'Approval reviewer',value:reviewer,source:mode==='configured'?dir.includes('other')?'/fixture/other/.codex/config.toml':'/fixture/codex/config.toml':'Hivemind session launch flags',state:mode==='configured'?'configured':'requested'},
   {key:'sandbox',label:'Sandbox',value:'workspace-write',source:mode==='configured'?'/fixture/codex/config.toml':'Hivemind session launch flags',state:mode==='configured'?'configured':'requested'},
   {key:'writable',label:'Writable folders',value:dir+' · /fixture/cache',source:'Workspace and configured roots',state:'configured'},
   {key:'network',label:'Network',value:'Unknown before launch',source:'Host policy',state:'unknown'},
   {key:'host',label:'Administrator and host policy',value:'Unknown in full; enforced by Codex at launch',source:'Managed/cloud policy and OS sandbox',state:'unknown'}],warnings:['Local preview only. Host and cloud restrictions remain enforced.']};break;
 }
 }}catch(e){status=500;value={error:e.message};}
 await route.fulfill({status,contentType:'application/json',body:JSON.stringify(value)});
});
try{
 await page.goto('http://127.0.0.1:9261/');
 const resume=page.getByRole('button',{name:'Resume in terminal',exact:true});await resume.waitFor();
 await page.getByRole('button',{name:'New Codex session',exact:true}).click();const dialog=page.getByRole('dialog',{name:'New terminal',exact:true});
 const permissions=dialog.getByRole('region',{name:'Codex permissions'}),choice=permissions.getByLabel('Codex permissions choice');
 await permissions.getByText('Guardrails and sources',{exact:true}).click();await permissions.getByText(/Choice from Saved Hivemind preference/).waitFor();assert.equal(await selectValue(choice),'configured');assert.equal(await permissions.getByRole('button',{name:'Refresh permissions'}).count(),1);
await permissions.locator('dd').filter({hasText:/^auto_review/}).waitFor();await permissions.getByText('/fixture/codex/config.toml',{exact:true}).first().waitFor();
 assert.equal(calls.filter(c=>c.method==='Open'||c.method==='Place').length,0);
 await choice.focus();await page.keyboard.press('End');await page.keyboard.press('Enter');await permissions.locator('dd').filter({hasText:/^user/}).waitFor();assert.equal(await selectValue(choice),'ask');
 await permissions.getByRole('button',{name:'Save choice as default'}).click();await permissions.getByText('Saved for future Codex terminal sessions.',{exact:true}).waitFor();assert.equal(saved,'ask');await permissions.getByText(/Choice from Saved Hivemind preference/).waitFor();
 await page.screenshot({path:output+'/new-permissions-desktop.png',fullPage:true});
 await page.setViewportSize({width:600,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));await page.screenshot({path:output+'/new-permissions-narrow.png',fullPage:true});assert(await dialog.evaluate(e=>e.scrollWidth<=e.clientWidth+1),'permission dialog no horizontal overflow');
 await dialog.getByRole('button',{name:'Open',exact:true}).click();await dialog.waitFor({state:'hidden'});assert(calls.some(c=>c.method==='Place'&&c.args[0].codexPermission===''));
 // Saved default is used again, while an explicit per-session choice wins.
 await page.getByRole('button',{name:'New Codex session',exact:true}).click();await permissions.getByText('workspace-write',{exact:false}).first().waitFor();assert(!(await permissions.getByRole('button',{name:'Refresh permissions'}).isVisible()),'launch dialog keeps permissions to one line');await permissions.getByText('Guardrails and sources',{exact:true}).click();await permissions.getByText(/Choice from Saved Hivemind preference/).waitFor();assert.equal(await selectValue(choice),'ask');await selectOption(choice, 'automatic');managed=true;await permissions.getByRole('button',{name:'Refresh permissions'}).click();await permissions.getByText(/conflicts with allowed_approvals_reviewers/).waitFor();assert(await dialog.getByRole('button',{name:'Open',exact:true}).isDisabled());
 managed=false;unsupported=true;await selectOption(choice, 'ask');await permissions.getByText(/does not advertise/).waitFor();assert(await dialog.getByRole('button',{name:'Open',exact:true}).isDisabled());
 unsupported=false;await selectOption(choice, 'configured');await dialog.getByLabel('Repository',{exact:true}).fill('/fixture/other');await permissions.getByText('/fixture/other/.codex/config.toml',{exact:true}).waitFor();await permissions.locator('dd').filter({hasText:/^user/}).waitFor();
 fail=true;await permissions.getByRole('button',{name:'Refresh permissions'}).click();await permissions.getByText('Fixture permission read failed',{exact:true}).waitFor();assert(await dialog.getByRole('button',{name:'Open',exact:true}).isDisabled());
 fail=false;await dialog.getByRole('button',{name:'Cancel',exact:true}).click();await dialog.waitFor({state:'hidden'});
 await page.setViewportSize({width:1440,height:1100});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1'));
 const resumePermissions=page.getByRole('region',{name:'Codex permissions'});await selectOption(resumePermissions.getByLabel('Codex permissions choice'), 'ask');await resumePermissions.getByText(/Choice from This session/).waitFor();await resume.focus();await page.keyboard.press('Enter');
 for(let i=0;i<100&&!calls.some(c=>c.method==='Place'&&c.args[0].resume==='fixture-session');i++)await new Promise(r=>setTimeout(r,20));
 assert(calls.some(c=>c.method==='Place'&&c.args[0].resume==='fixture-session'&&c.args[0].codexPermission==='ask'));
 assert.deepEqual(errors,[]);console.log('PASS: configured auto-review provenance, explicit keyboard Ask me, saved default/reopen, new/resume requests, project source change, managed/unsupported/read failures block launch, narrow160%. '+output);
}catch(e){console.error(errors,calls.slice(-12));console.error((await page.locator('body').innerText()).slice(-2500));await page.screenshot({path:output+'/failure.png',fullPage:true});throw e;}finally{await browser.close();await vite.close();}
