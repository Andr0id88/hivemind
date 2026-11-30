import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const base=process.env.CONTEXT_TEST_URL||'http://127.0.0.1:19273',out=process.env.CONTEXT_REVIEW_DIR||'/tmp/hivemind-context';await fs.mkdir(out,{recursive:true});
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1440,height:1100}});page.setDefaultTimeout(12000);const errors=[];page.on('pageerror',e=>errors.push(e.message));
await page.addInitScript(()=>{
 window.fixtureCalls=[];window.fixtureTabStatus='running';window.fixtureTarget={agent:'codex',session:'codex-main',pane:'%1',tab:''};
 const at=new Date().toISOString();window.fixtureItems=[
 {agent:'codex',session:'codex-main',title:'Current Codex session',project:'/fixture/repo',pid:101,pane:{id:'%1',socket:'hivemind'},state:'working',since:at,context:{tokens:64000,limit:128000,at,stale:false,source:'Reported active context'}},
 {agent:'claude',session:'claude-main',title:'Claude working on the same repository',project:'/fixture/repo',pid:102,pane:{id:'%2',socket:'hivemind'},state:'working',since:at,context:{tokens:164000,limit:200000,at,stale:false,source:'Statusline request input, including cache'}},
 {agent:'copilot',session:'copilot-main',title:'Copilot without recorded window usage',project:'/fixture/repo',pid:103,state:'working',since:at,context:{at:'',stale:false,reason:'This session file does not report current context usage'}},
 ];
});
await page.route(base+'/',r=>r.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js';import App from '/scripts/fixtures/context-window.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(App,{target:document.getElementById('app')});</script></body></html>`}));
await page.route('**/src/lib/keys/global.ts',r=>r.fulfill({contentType:'text/javascript',body:`export const go=()=>{};`}));
await page.route('**/src/lib/terminals.svelte.ts',r=>r.fulfill({contentType:'text/javascript',body:`export const terminals={active:'fixture-tab',get tabs(){return [{id:'fixture-tab',status:window.fixtureTabStatus}]},context:async()=>window.fixtureTarget,focusActive:()=>true};`}));
await page.route('**/src/lib/api/rpc.ts',r=>r.fulfill({contentType:'text/javascript',body:`export const errText=e=>e.message;export const service=name=>async(method,...args)=>{window.fixtureCalls.push({name,method,args});if(name==='InboxService')return structuredClone(window.fixtureItems);if(name==='SettingsService'&&method==='All')return {values:{},problems:[],path:''};if(method==='Schema')return [];if(name==='BoardService')return {items:[],paused:true};if(name==='InstallHealthService')return {initialSetup:false};if(name==='TerminalService'&&method==='List')return [{id:'direct-tab',pid:102}];if(name==='BudgetService')return {budgets:[],warnings:[]};return [];};`}));
const terminal=page.getByRole('dialog',{name:'Active terminal context'});
const refresh=()=>page.evaluate(async()=>{const {inbox}=await import('/src/lib/inbox.svelte.ts');await inbox.refresh()});
try{
 await page.goto(base);await page.getByRole('heading',{name:'Overview',exact:true}).waitFor();
 const running=page.getByRole('list',{name:'Running agents, those that need you first'});await running.getByText('Context 50%',{exact:true}).waitFor();assert.equal(await running.getByRole('meter').count(),2);assert.equal(await running.getByText('High context',{exact:true}).count(),1);
 await running.getByText('Context 82%',{exact:true}).click();await page.getByText(/exact auto-compact threshold depends/).waitFor();await page.screenshot({path:out+'/overview-desktop.png',fullPage:true});
 await page.getByRole('button',{name:'Inspect active context'}).click();await terminal.getByText(/64.*128.*50%/).waitFor();assert.equal(await terminal.getByText('High context',{exact:true}).count(),0,'same project cannot leak another session context');
 await page.evaluate(()=>window.fixtureItems[0].context={tokens:120000,limit:128000,at:new Date(Date.now()-3600000).toISOString(),stale:true,source:'Reported active context'});await refresh();await terminal.getByText('Last observed',{exact:true}).waitFor();assert.equal(await terminal.getByText('High context',{exact:true}).count(),0);
 await page.evaluate(()=>window.fixtureItems[0].context={tokens:12000,at:new Date().toISOString(),stale:false,reason:'Window size was not reported'});await refresh();await terminal.getByText(/window unknown/).waitFor();assert.equal(await terminal.getByRole('meter').count(),0,'unknown capacity is not fabricated');
 await page.evaluate(()=>window.fixtureItems[0].context={at:new Date().toISOString(),stale:false,reason:'Waiting for a context reading after compaction'});await refresh();await terminal.getByText('Context unavailable',{exact:true}).waitFor();await terminal.getByText(/after compaction/).waitFor();
 await page.evaluate(()=>window.fixtureTarget={agent:'claude',session:'',pane:'',tab:'direct-tab'});await terminal.getByText(/164.*200.*82%/).waitFor();
 await page.evaluate(()=>window.fixtureTarget={agent:'codex',session:'unknown-session',pane:'%1',tab:''});await terminal.getByText('Context unavailable',{exact:true}).waitFor();assert.equal(await terminal.getByRole('meter').count(),0,'explicit unmatched session never falls back to another pane');
 await page.evaluate(()=>window.fixtureTabStatus='ended');await terminal.getByText(/Focus a terminal pane running an agent/).waitFor();await page.keyboard.press('Escape');await terminal.waitFor({state:'hidden'});
 for(const width of [800,390]){await page.setViewportSize({width,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));await page.screenshot({path:`${out}/overview-${width}-160.png`,fullPage:true});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'page fits narrow text scale');}
 assert.deepEqual(errors,[]);assert.equal(await page.evaluate(()=>window.fixtureCalls.filter(c=>/Open|Place|Launch|Execute|Compact|Set/.test(c.method)).length),0);console.log('PASS context UI: compact Overview, on-demand terminal dialog, exact matching, stale/unknown/compaction, narrow160%.');
}finally{await browser.close();}
