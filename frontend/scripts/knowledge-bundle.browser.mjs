// Real Library and backup dialog, synthetic RPC only. Archive validation,
// on-disk restore and racing sync workers are tested separately in Go.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
import {svelte} from '@sveltejs/vite-plugin-svelte';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const output=process.env.KNOWLEDGE_BUNDLE_DIR||'/tmp/hivemind-knowledge-bundle';await fs.mkdir(output,{recursive:true});
const vite=await createServer({configFile:false,plugins:[svelte()],root:fileURLToPath(new URL('../',import.meta.url)),cacheDir:'/tmp/vite-bundle-cache',optimizeDeps:{include:['svelte']},server:{host:'127.0.0.1',port:9265,strictPort:true},clearScreen:false});await vite.listen();
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN,headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1440,height:1100},reducedMotion:'reduce'});page.setDefaultTimeout(12000);
const errors=[],calls=[];page.on('pageerror',e=>errors.push(e.stack||e.message));
const A='/fixture/config/instructions/global.md';let disk='Original local rules',failure='',partial=false;
const omission={path:'vault/private-note.md',reason:'Recognized credential material; file omitted without rewriting'};
const entries=[{path:'instructions/source.md',size:80,sha256:'a'.repeat(64)},{path:'skills/check/SKILL.md',size:40,sha256:'b'.repeat(64)},{path:'vault/MEMORY.md',size:60,sha256:'c'.repeat(64)}];
await page.route('http://127.0.0.1:9265/',r=>r.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import {mount} from '/@fs/tmp/vite-bundle-cache/deps/svelte.js';import App from '/scripts/fixtures/knowledge.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(App,{target:document.getElementById('app')});</script></body></html>`}));
await page.route('**/src/lib/api/rpc.ts*',r=>r.fulfill({contentType:'text/javascript',body:`export const errText=e=>e.message;export const service=name=>async(method,...args)=>{const r=await fetch('/fixture-rpc',{method:'POST',body:JSON.stringify({name,method,args})});const v=await r.json();if(!r.ok)throw new Error(v.error);return v;};`}));
await page.route('**/fixture-rpc',async route=>{
 const {name,method,args}=route.request().postDataJSON();calls.push({name,method,args});let value=null,status=200;
 try{if(failure===method)throw Error(method==='ApplyBundleRestore'?'Destination changed since the preview; preview again':'Fixture archive could not be read');switch(method){
 case 'List':value={entries:[{path:A,name:'Shared instructions',kind:'instructions',description:'Fixture',agents:[],readOnly:false,shared:true,exists:true}],warnings:[],vault:'/fixture/memory',source:{source:A,sourceExists:true,targets:[]},audit:[]};break;
 case 'SyncStatus':value={scopes:[],checked:'',worker:'',updated:0,errors:[]};break;
 case 'Open':value={path:A,resolved:A,text:disk,revision:disk};break;
 case 'RecoveryDrafts':value={drafts:[],warnings:[]};break;
 case 'PreviewBundleExport':value={token:'export-reviewed',filename:'hivemind-global-knowledge.zip',manifest:{version:1,scope:'global',selections:['instructions','skills','vault'],created:new Date().toISOString(),syncRequested:true,entries,omissions:[omission]}};break;
 case 'SaveBundleExport':assert.equal(args[0],'export-reviewed');value=args[1];break;
 case 'PreviewBundleRestore':value={token:'restore-reviewed',scope:args[1].scope,changes:entries.map((e,i)=>({...e,destination:i===0?A:i===1?'/fixture/home/.agents/skills/check/SKILL.md':'/fixture/relocated-memory/MEMORY.md',action:i===0?'replace':'create',existed:i===0,before:i===0?disk:'',after:i===0?'Restored local rules':'Portable text and a [relative link](guide.md)'})),warnings:['Automatic sync for this scope will be paused. Restored instructions require reviewed adoption before agent files update.','Recovery copies remain unchanged; compare them before saving.'],omissions:[omission]};break;
 case 'ApplyBundleRestore':assert.equal(args[0],'restore-reviewed');disk='Restored local rules';value={journal:'/fixture/data/knowledge-restores/recovery-123',applied:partial?1:3,complete:!partial,error:partial?'Restore stopped after one file: fixture disk full':''};break;
 }}catch(e){status=500;value={error:e.message};}
 await route.fulfill({status,contentType:'application/json',body:JSON.stringify(value)});
});
try{
 await page.goto('http://127.0.0.1:9265/');const editor=page.getByRole('textbox',{name:'File contents'});await editor.waitFor();
 const trigger=page.getByRole('button',{name:'Portable backup',exact:true});await trigger.focus();await page.keyboard.press('Enter');
 const dialog=page.getByRole('dialog',{name:'Portable knowledge backup',exact:true});await dialog.waitFor();await dialog.getByText('Personal · all projects',{exact:true}).waitFor();
 await dialog.getByLabel('User-owned skill bundles, including supporting files').check();await dialog.getByLabel('Memory vault Markdown and indexes').check();await dialog.getByRole('button',{name:'Preview backup',exact:true}).click();
 await dialog.getByRole('heading',{name:'Review backup inventory'}).waitFor();assert.deepEqual(calls.find(c=>c.method==='PreviewBundleExport').args,['global',{instructions:true,skills:true,vault:true}]);await dialog.getByText(omission.path,{exact:true}).waitFor();
 assert.equal(calls.filter(c=>c.method==='SaveBundleExport').length,0);assert(await dialog.getByRole('button',{name:'Save backup',exact:true}).isDisabled());
 await page.screenshot({path:output+'/export-desktop.png',fullPage:true});await dialog.getByLabel('I reviewed the included files and omissions').check();await dialog.getByLabel('Backup output path').fill('/fixture/backups/my-knowledge.zip');await dialog.getByRole('button',{name:'Save backup',exact:true}).focus();await page.keyboard.press('Enter');await dialog.getByRole('heading',{name:'Backup saved'}).waitFor();
 await dialog.getByRole('button',{name:'Done',exact:true}).click();await dialog.waitFor({state:'hidden'});await page.waitForFunction(()=>document.activeElement?.textContent==='Portable backup');
 await trigger.click();await dialog.getByRole('button',{name:'Restore a backup',exact:true}).click();await dialog.getByLabel('Backup input path').fill('/fixture/backups/my-knowledge.zip');await dialog.getByLabel('Restore vault mapping').fill('/fixture/relocated-memory');
 failure='PreviewBundleRestore';await dialog.getByRole('button',{name:'Preview restore',exact:true}).click();await dialog.getByText('Fixture archive could not be read',{exact:true}).waitFor();assert.equal(calls.filter(c=>c.method==='ApplyBundleRestore').length,0);
 failure='';await dialog.getByRole('button',{name:'Preview restore',exact:true}).click();await dialog.getByRole('heading',{name:'Review restore changes'}).waitFor();assert.deepEqual(calls.filter(c=>c.method==='PreviewBundleRestore').at(-1).args,['/fixture/backups/my-knowledge.zip',{scope:'global',vault:'/fixture/relocated-memory'}]);
 await dialog.locator('summary').filter({hasText:'instructions/source.md'}).click();await dialog.getByText('Original local rules',{exact:true}).waitFor();await dialog.getByText('Restored local rules',{exact:true}).waitFor();assert(await dialog.getByRole('button',{name:'Restore reviewed files',exact:true}).isDisabled());
 await page.screenshot({path:output+'/restore-desktop.png',fullPage:true});await page.setViewportSize({width:600,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));await page.screenshot({path:output+'/restore-narrow.png',fullPage:true});assert(await dialog.evaluate(e=>e.scrollWidth<=e.clientWidth+1),'no narrow horizontal overflow');
 await dialog.getByLabel('I reviewed these destinations and changes').check();failure='ApplyBundleRestore';await dialog.getByRole('button',{name:'Restore reviewed files',exact:true}).click();await dialog.getByText('Destination changed since the preview; preview again',{exact:true}).waitFor();assert.equal(disk,'Original local rules');assert.equal(await dialog.getByRole('button',{name:'Restore reviewed files',exact:true}).count(),0,'stale token cannot retry');
 failure='';await dialog.getByRole('button',{name:'Preview restore',exact:true}).click();await dialog.getByLabel('I reviewed these destinations and changes').check();partial=true;await dialog.getByRole('button',{name:'Restore reviewed files',exact:true}).click();await dialog.getByRole('heading',{name:'Restore stopped',exact:true}).waitFor();await dialog.getByText('/fixture/data/knowledge-restores/recovery-123',{exact:true}).waitFor();await dialog.getByText('Restore stopped after one file: fixture disk full',{exact:true}).waitFor();
 await dialog.getByRole('button',{name:'Done',exact:true}).click();await dialog.waitFor({state:'hidden'});assert.equal(await editor.inputValue(),'Restored local rules');
 await trigger.click();await dialog.getByRole('button',{name:'Restore a backup',exact:true}).click();await dialog.getByLabel('Backup input path').fill('/fixture/backups/my-knowledge.zip');await dialog.getByRole('button',{name:'Preview restore',exact:true}).click();await dialog.getByLabel('I reviewed these destinations and changes').check();partial=false;await dialog.getByRole('button',{name:'Restore reviewed files',exact:true}).click();await dialog.getByRole('heading',{name:'Restore complete',exact:true}).waitFor();
 await page.keyboard.press('Escape');await dialog.waitFor({state:'hidden'});await page.waitForFunction(()=>document.activeElement?.textContent==='Portable backup');
 assert.deepEqual(errors,[]);console.log('PASS: exact selection, inventory/omissions, explicit export review, mapping/compare, restore review, read/stale/partial failure, completion, keyboard focus and narrow 160%. '+output);
}catch(e){console.error(errors,calls.slice(-8));console.error((await page.locator('body').innerText()).slice(-2500));await page.screenshot({path:output+'/failure.png',fullPage:true});throw e}finally{await browser.close();await vite.close();}
