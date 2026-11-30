// The actual New terminal dialog with synthetic RPC only. No agents or tmux run.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
import {svelte} from '@sveltejs/vite-plugin-svelte';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const output=process.env.NEW_TERMINAL_REVIEW_DIR||'/tmp/hivemind-new-terminal';await fs.mkdir(output,{recursive:true});
const vite=await createServer({configFile:false,plugins:[svelte()],root:fileURLToPath(new URL('../',import.meta.url)),cacheDir:'/tmp/vite-new-terminal',optimizeDeps:{include:['svelte']},server:{watch:null,host:'127.0.0.1',port:9268,strictPort:true},clearScreen:false});await vite.listen();
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN,headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1280,height:900},reducedMotion:'reduce'});page.setDefaultTimeout(8000);
const errors=[],calls=[];page.on('pageerror',e=>errors.push(e.stack||e.message));
const project='/fixture/home/atlas',favs=['/fixture/home/atlas','/fixture/home/beacon','/fixture/home/compass'];
await page.route('http://127.0.0.1:9268/',r=>r.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import {mount} from '/@fs/tmp/vite-new-terminal/deps/svelte.js';import App from '/scripts/fixtures/new-terminal.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(App,{target:document.getElementById('app')});</script></body></html>`}));
await page.route('**/src/lib/api/rpc.ts*',r=>r.fulfill({contentType:'text/javascript',body:`export const errText=e=>e.message;export const service=name=>async(method,...args)=>{const r=await fetch('/fixture-rpc',{method:'POST',body:JSON.stringify({name,method,args})});const v=await r.json();if(!r.ok)throw new Error(v.error);return v;};`}));
await page.route('**/fixture-rpc',async route=>{
 const {name,method,args}=route.request().postDataJSON();calls.push({name,method,args});let value=null;
 switch(name+'.'+method){
 case 'SettingsService.All':value={values:Object.fromEntries(Object.entries({'defaults.agent':'claude','defaults.codex_permissions':'configured','ui.motion':'reduce','ui.scale':1}).map(([k,value])=>[k,{value,source:'ui'}])),problems:[],path:'/fixture/hivemind.toml'};break;
 case 'SettingsService.Schema':case 'TerminalService.List':case 'InboxService.Get':case 'TaskService.List':value=[];break;
 case 'SessionsService.ProjectFavourites':value=favs;break;
 case 'SessionsService.Directories':value=[project,'/fixture/delta'];break;
 case 'DirectoryService.Home':value='/fixture/home';break;
 // Gemini's catalog comes from agy and arrives late: the summary must not be read before it does.
 case 'ModelService.Choices':if(args[0]==='gemini')await new Promise(r=>setTimeout(r,400));value={current:{model:'fixture-model',source:'fixture'},models:[{id:'fixture-model',name:'Fixture model'},{id:'fixture-small',name:'Fixture small'}]};break;
 case 'TerminalService.Output':value={chunks:[],last:0};break;
 case 'TerminalService.OpenWorkspace':value={id:'fixture-workspace',title:'Workspace',dir:project};break;
 case 'TerminalService.Open':value={id:'fixture-tab',title:'Shell',dir:project};break;
 case 'TerminalService.PermissionPreview':value={mode:args[1]||'configured',source:'Saved Hivemind preference',error:'',capability:{version:'codex-cli fixture',supported:true,problem:''},fields:[{key:'reviewer',label:'Approval reviewer',value:'auto_review',source:'/fixture/codex/config.toml',state:'configured'},{key:'sandbox',label:'Sandbox',value:'workspace-write',source:'/fixture/codex/config.toml',state:'configured'}],warnings:[]};break;
 }
 await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(value)});
});
const dialog=page.getByRole('dialog',{name:'New terminal',exact:true});
const launches=()=>calls.filter(c=>c.name==='TerminalService'&&(c.method==='Place'||c.method==='Open'));
async function show(){await page.getByRole('button',{name:'Open new terminal',exact:true}).click();await dialog.waitFor();await page.waitForFunction(()=>document.querySelector('input[aria-label="Repository"]')?.value);await page.waitForFunction(()=>document.activeElement?.closest('[role=dialog]')&&document.activeElement.getAttribute('role')!=='dialog');}
async function launched(n){for(let i=0;i<100&&launches().length<n;i++)await new Promise(r=>setTimeout(r,20));assert.equal(launches().length,n,'launch count');await dialog.waitFor({state:'hidden'});return launches()[n-1];}
const checked=name=>dialog.getByRole('radiogroup',{name}).getByRole('radio',{checked:true});
// Each agent choice's row (by its top) and whether its mark, name or key cap is cut off.
const agentRow=()=>dialog.getByRole('radiogroup',{name:'Agent'}).evaluate(g=>[...g.querySelectorAll('[role=radio]')].map(b=>{const r=b.getBoundingClientRect(),parts=[...b.querySelectorAll('.agent-icon,.prompt,.name,kbd')];return {value:b.dataset.value,top:Math.round(r.top),w:Math.round(r.width),need:b.scrollWidth,name:[b.querySelector('.name').scrollWidth,b.querySelector('.name').clientWidth],clipped:b.scrollWidth>b.clientWidth+1||parts.some(p=>{const q=p.getBoundingClientRect();return q.left<r.left-1||q.right>r.right+1||p.scrollWidth>p.clientWidth+1;}),parts:parts.length};}));
try{
 await page.goto('http://127.0.0.1:9268/');
 await show();await page.waitForFunction(()=>document.querySelector('input[aria-label="Repository"]')?.value==='~/atlas');await page.screenshot({path:output+'/dialog-desktop.png'});
 // Leader n, Enter: the defaults launch at once. Nothing runs yet, so it is a window.
 assert.equal(await checked('Placement').getAttribute('data-value'),'window');
 await page.keyboard.press('Enter');
 let l=await launched(1);assert.equal(l.method,'Place');assert.equal(l.args[0].kind,'claude');assert.equal(l.args[0].dir,project);assert.equal(l.args[1],'window');assert.equal(l.args[0].name,'atlas · claude');
 // Single keys choose agent, placement and a favourite; Enter still launches.
 await show();await page.keyboard.press('x');assert.equal(await checked('Agent').getAttribute('data-value'),'codex');
 await page.keyboard.press('r');assert.equal(await checked('Placement').getAttribute('data-value'),'right');assert(await dialog.getByLabel('Window name',{exact:true}).isDisabled(),'a split has no window name');
 await page.keyboard.press('2');assert.equal(await dialog.getByLabel('Repository',{exact:true}).inputValue(),'~/beacon','home paths show with a tilde');
 await dialog.getByText('auto_review · workspace-write',{exact:true}).waitFor();assert.equal(await dialog.getByLabel('What opens').innerText(),'Codex · fixture-model · split right · beacon');await page.screenshot({path:output+'/dialog-codex.png'});
 await page.keyboard.press('4');assert.equal(await dialog.getByLabel('Repository',{exact:true}).inputValue(),'/fixture/delta','digits continue into recent folders');await page.keyboard.press('2');
 await page.keyboard.press('Enter');l=await launched(2);assert.equal(l.args[0].kind,'codex');assert.equal(l.args[0].dir,favs[1]);assert.equal(l.args[1],'right');assert.equal(l.args[0].name,'');
 // Arrows move within a row; letters typed in a field stay text; Alt reaches them from a field.
 await show();assert.equal(await checked('Agent').getAttribute('data-value'),'codex','agent is remembered');assert.equal(await checked('Placement').getAttribute('data-value'),'window','placement starts on New window again after a split');
 await page.keyboard.press('ArrowLeft');assert.equal(await checked('Agent').getAttribute('data-value'),'claude');assert(await checked('Agent').evaluate(e=>e===document.activeElement),'focus follows the arrow');
 const repo=dialog.getByLabel('Repository',{exact:true});await repo.focus();await repo.fill('');await page.keyboard.type('/fixture/sdx');assert.equal(await repo.inputValue(),'/fixture/sdx');assert.equal(await checked('Agent').getAttribute('data-value'),'claude');
 await page.keyboard.press('Alt+s');assert.equal(await checked('Agent').getAttribute('data-value'),'shell');assert(await dialog.getByRole('button',{name:'Model',exact:true}).isDisabled());
 await page.keyboard.press('Alt+t');assert.equal(await checked('Placement').getAttribute('data-value'),'tab');
 // Ctrl Enter launches from a control whose own Enter does something else.
 await dialog.getByRole('button',{name:/Find/}).focus();await page.keyboard.press('Control+Enter');l=await launched(3);assert.equal(l.method,'Open');assert.equal(l.args[0].kind,'shell');assert.equal(l.args[0].dir,'/fixture/sdx');
 // g chooses Gemini, fourth among the agents, with its mark and a model; Enter launches it.
 await show();assert.deepEqual(await dialog.getByRole('radiogroup',{name:'Agent'}).getByRole('radio').evaluateAll(els=>els.map(e=>e.dataset.value)),['claude','codex','copilot','gemini','shell']);
 let row=await agentRow();assert.equal(new Set(row.map(c=>c.top)).size,1,`desktop: all five agent choices share one line ${JSON.stringify(row)}`);
 assert(row.every(c=>!c.clipped&&c.parts===3),`desktop: every choice shows its mark, name and key cap unclipped ${JSON.stringify(row)}`);
 await page.keyboard.press('g');assert.equal(await checked('Agent').getAttribute('data-value'),'gemini');
 assert(await dialog.getByRole('radio',{name:/Gemini/}).locator('.agent-icon[data-agent="gemini"] svg path').count()>0,'Gemini mark rendered');
 assert(!(await dialog.getByRole('button',{name:'Model',exact:true}).isDisabled()),'Gemini has a model choice');
 await dialog.getByLabel('What opens').filter({hasText:/^Gemini · fixture-model · new window · atlas$/}).waitFor();assert.equal(await dialog.getByLabel('What opens').innerText(),'Gemini · fixture-model · new window · atlas');await page.screenshot({path:output+'/dialog-gemini.png'});
 await page.keyboard.press('Enter');l=await launched(4);assert.equal(l.method,'Place');assert.equal(l.args[0].kind,'gemini');assert.equal(l.args[0].dir,project);assert.equal(l.args[1],'window');
 // m and f open their pickers and Esc returns to the form; Cancel's Enter cancels.
 await show();await page.keyboard.press('c');await page.keyboard.press('m');await page.getByRole('dialog',{name:'Choose Claude Code model',exact:true}).waitFor();await page.keyboard.press('Escape');await dialog.waitFor();
 await page.keyboard.press('f');await page.getByRole('dialog',{name:'Find project folder',exact:true}).waitFor();await page.keyboard.press('Escape');await dialog.waitFor();
 await page.setViewportSize({width:420,height:900});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.3'));await page.screenshot({path:output+'/dialog-narrow.png'});
 row=await agentRow();assert.deepEqual([...new Set(row.map(c=>c.top))].length,3,`narrow 130%: the agent row wraps into the 2x3 grid ${JSON.stringify(row)}`);
 assert(row.every(c=>!c.clipped),`narrow 130%: nothing clipped ${JSON.stringify(row)}`);assert(await dialog.evaluate(e=>e.scrollWidth<=e.clientWidth+1),'no horizontal overflow when narrow');
 await dialog.getByRole('button',{name:'Cancel',exact:true}).focus();await page.keyboard.press('Enter');await dialog.waitFor({state:'hidden'});assert.equal(launches().length,4);
 assert.deepEqual(errors,[]);console.log('PASS: Enter launches defaults on open; single-key agent (Gemini on g), placement and favourite; arrows; typing stays text; Alt from fields; Ctrl Enter; pickers; narrow 130%. Fixture RPC only. '+output);
}catch(e){console.error(errors,calls.slice(-8));await page.screenshot({path:output+'/failure.png'});throw e;}finally{await browser.close();await vite.close();}
