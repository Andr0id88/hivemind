// Actual Library components, synthetic RPC journal and disk, isolated Vite.
// Backend crash/durability/permissions are exercised separately by Go tests.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { createServer } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
const { chromium }=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const output=process.env.KNOWLEDGE_RECOVERY_DIR||'/tmp/hivemind-draft-recovery';await fs.mkdir(output,{recursive:true});
const vite=await createServer({configFile:false,plugins:[svelte()],root:fileURLToPath(new URL('../',import.meta.url)),cacheDir:'/tmp/vite-recovery-cache',optimizeDeps:{include:['svelte']},server:{host:'127.0.0.1',port:9259,strictPort:true},clearScreen:false});await vite.listen();
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN,headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1440,height:1100},reducedMotion:'reduce'});page.setDefaultTimeout(12000);
const errors=[],calls=[];page.on('pageerror',e=>errors.push(e.stack||e.message));
const A='/fixture/instructions/global.md',B='/fixture/memory/other.md',C='/fixture/moved/old.md';
const doc=(path,text,revision)=>({path,resolved:path,text,revision});
const disk=new Map([[A,doc(A,'Original rules','r1')],[B,doc(B,'External disk edit','r2')]]);
const draft=(id,path,text,original,revision)=>({id,scope:'global',doc:doc(path,original,revision),text,updated:new Date().toISOString(),version:1});
const journal=new Map([['a',draft('a',A,'Recovered rules','Original rules','r1')],['b',draft('b',B,'Recovered conflicting draft','Old disk text','r1')],['c',draft('c',C,'Moved file recovery','Old file','r1')]]);
let failRemember=false;const held=new Map();const waitHeld=async text=>{for(let i=0;i<100&&!held.get(text)?.release;i++)await new Promise(r=>setTimeout(r,20));assert(held.get(text)?.release);};
await page.route('http://127.0.0.1:9259/',r=>r.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import {mount} from '/@fs/tmp/vite-recovery-cache/deps/svelte.js';import App from '/scripts/fixtures/knowledge.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(App,{target:document.getElementById('app')});</script></body></html>`}));
await page.route('**/src/lib/api/rpc.ts*',r=>r.fulfill({contentType:'text/javascript',body:`export const errText=e=>e.message;export const service=name=>async(method,...args)=>{const r=await fetch('/fixture-rpc',{method:'POST',body:JSON.stringify({name,method,args})});const value=await r.json();if(!r.ok)throw new Error(value.error);return value;};`}));
await page.route('**/fixture-rpc',async route=>{
 const {name,method,args}=route.request().postDataJSON();calls.push({name,method,args});let value=null,status=200;
 try{
 switch(method){
 case 'List':value={entries:[...disk.values()].map(d=>({path:d.path,name:d.path===A?'Shared instructions':'Other note',kind:d.path===A?'instructions':'memories',description:'Fixture',agents:[],readOnly:false,shared:true,exists:true})),warnings:[],vault:'/fixture/memory',source:{source:A,sourceExists:true,targets:[]},audit:[]};break;
 case 'SyncStatus':value={scopes:[],checked:'',worker:'',updated:0,errors:[]};break;
 case 'Open':value=disk.get(args[1]);if(!value)throw Error('File is missing');break;
 case 'RecoveryDrafts':value={drafts:[...journal.values()],warnings:[]};break;
 case 'CompareDraft':{const d=journal.get(args[0]);if(!d)throw Error('Recovery entry removed');const current=disk.get(d.doc.path)||null;value={draft:d,current,conflict:!!current&&current.revision!==d.doc.revision,error:current?'':'This file is no longer in the library'};break;}
 case 'RememberDraft':{
  if(failRemember)throw Error('Fixture recovery disk is full');
  if(held.has(args[2])) await new Promise(resolve=>{held.get(args[2]).release=resolve;});
  const [scope,d,text]=args,id=[...journal.values()].find(x=>x.doc.path===d.path)?.id||d.path;
  if(text===d.text)journal.delete(id);else journal.set(id,{id,scope,doc:d,text,updated:new Date().toISOString(),version:1});break;}
 case 'Save':{const [scope,d,text]=args,current=disk.get(d.path);if(current.revision!==d.revision)throw Error('The file changed since the preview; look again');value=doc(d.path,text,current.revision+'x');disk.set(d.path,value);for(const [id,item]of journal)if(item.doc.path===d.path&&item.text===text)journal.delete(id);break;}
 case 'DiscardDraft':journal.delete(args[0]);break;
 case 'ClearRecovery':journal.clear();break;
 case 'ReviewSave':value={diff:{lines:[],tooLong:false},targets:[]};break;
 }
 }catch(e){status=500;value={error:e.message};}
 await route.fulfill({status,contentType:'application/json',body:JSON.stringify(value)});
});
try{
 await page.goto('http://127.0.0.1:9259/');const editor=page.getByRole('textbox',{name:'File contents'});await editor.waitFor();
 const recovery=page.getByRole('region',{name:'Draft recovery',exact:true});await recovery.getByText(A,{exact:true}).waitFor();
 assert.equal(await editor.inputValue(),'Original rules');assert.equal(calls.filter(c=>c.method==='Save').length,0);
 const row=path=>recovery.locator('.draft').filter({has:page.getByText(path,{exact:true})});
 await row(A).getByRole('button',{name:'Restore draft',exact:true}).focus();await page.keyboard.press('Enter');
 await page.waitForFunction(()=>document.querySelector('textarea')?.value==='Recovered rules');assert(await editor.evaluate(e=>e===document.activeElement));assert.equal(disk.get(A).text,'Original rules');
 await page.keyboard.press('Control+s');await page.waitForFunction(()=>document.querySelector('textarea')?.disabled===false);
 await page.waitForTimeout(100);assert.equal(disk.get(A).text,'Recovered rules');assert(![...journal.values()].some(d=>d.doc.path===A));assert.equal(await row(A).count(),0);
 await row(B).getByRole('button',{name:'Restore draft',exact:true}).click();const comparison=page.getByRole('region',{name:'Compare recovered draft',exact:true});
 await comparison.getByText('External disk edit',{exact:true}).waitFor();assert.equal(await editor.inputValue(),'Recovered rules');
 await page.screenshot({path:output+'/conflict-desktop.png',fullPage:true});
 await comparison.getByRole('button',{name:'Use recovered text as draft',exact:true}).focus();await page.keyboard.press('Enter');await page.waitForFunction(()=>document.querySelector('textarea')?.value==='Recovered conflicting draft');
 disk.set(B,doc(B,'Changed again after comparison','r3'));await page.keyboard.press('Control+s');await page.getByText('The file changed since the preview; look again',{exact:false}).waitFor();assert.equal(disk.get(B).text,'Changed again after comparison');assert.equal(await editor.inputValue(),'Recovered conflicting draft');
 await page.getByRole('button',{name:'Discard draft',exact:true}).click();await page.getByRole('button',{name:'Discard and reload',exact:true}).click();await page.waitForFunction(()=>document.querySelector('textarea')?.value==='Changed again after comparison');assert(![...journal.values()].some(d=>d.doc.path===B));
 await row(C).getByRole('button',{name:'Compare',exact:true}).click();await comparison.getByText('Moved file recovery',{exact:true}).waitFor();assert(await comparison.getByRole('button',{name:'Use recovered text as draft'}).isDisabled());await comparison.getByRole('button',{name:'Close comparison'}).focus();await page.keyboard.press('Enter');await page.waitForFunction(()=>document.activeElement?.textContent==='Compare');
 await editor.fill('New local draft B');await page.getByText('Recovery copy saved locally',{exact:true}).waitFor();
 await page.getByRole('button',{name:/Shared instructions/}).click();await editor.fill('New local draft A');await page.getByText('Recovery copy saved locally',{exact:true}).waitFor();
 assert.equal(journal.size,3);await page.reload();await row(A).getByRole('button',{name:'Compare',exact:true}).click();await comparison.getByText('New local draft A',{exact:true}).waitFor();
 await page.setViewportSize({width:600,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));
 await page.screenshot({path:output+'/recovery-narrow.png',fullPage:true});assert(await recovery.evaluate(e=>e.scrollWidth<=e.clientWidth+1),'recovery has no horizontal overflow');assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),600);
 await comparison.getByRole('button',{name:'Close comparison'}).focus();await page.keyboard.press('Enter');await page.waitForFunction(()=>document.activeElement?.textContent==='Compare');
 await row(C).getByRole('button',{name:'Discard recovery'}).focus();await page.keyboard.press('Enter');await page.waitForFunction(()=>document.activeElement?.tagName==='H2'&&document.activeElement?.textContent==='Draft recovery');assert.equal(journal.size,2);
 await recovery.getByRole('button',{name:'Clear all recovery data',exact:true}).click();assert.equal(journal.size,2);await recovery.getByRole('button',{name:'Keep recovery data'}).focus();await page.keyboard.press('Enter');await page.waitForFunction(()=>document.activeElement?.textContent==='Clear all recovery data');assert.equal(journal.size,2);
 await recovery.getByRole('button',{name:'Clear all recovery data',exact:true}).click();await recovery.getByRole('button',{name:'Confirm clear recovery'}).focus();await page.keyboard.press('Enter');await recovery.getByText('All recovery data cleared.',{exact:true}).waitFor();assert.equal(journal.size,0);await page.waitForFunction(()=>document.activeElement?.tagName==='H2');
 held.set('queued older',{});held.set('queued latest',{});await editor.fill('queued older');await waitHeld('queued older');await editor.fill('queued latest');await page.waitForTimeout(500);held.get('queued older').release();await waitHeld('queued latest');assert.equal(await page.getByText('Recovery copy saved locally',{exact:true}).count(),0);await page.getByText('Saving recovery copy…',{exact:true}).waitFor();held.get('queued latest').release();await page.getByText('Recovery copy saved locally',{exact:true}).waitFor();
 failRemember=true;await editor.fill('Still editable on recovery failure');await page.getByText('Recovery not saved: Fixture recovery disk is full',{exact:true}).waitFor();assert.equal(await editor.inputValue(),'Still editable on recovery failure');
 assert.deepEqual(errors,[]);console.log('PASS: recovery offer, keyboard restore/focus, compare conflicts, post-compare stale save, discard/save cleanup, missing path, multiple drafts/reload, clear confirmation, visible write failure, narrow 160%. '+output);
}catch(e){console.error('Browser errors:',errors,'RPC calls:',calls.slice(-10));console.error((await page.locator('body').innerText()).slice(0,2000));await page.screenshot({path:output+'/failure.png',fullPage:true});throw e;}finally{await browser.close();await vite.close();}
