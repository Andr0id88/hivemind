// Exercise real Knowledge components with isolated RPC state; no user files change.
import assert from 'node:assert/strict';
const { chromium }=await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const base=process.env.KNOWLEDGE_TEST_URL || 'http://127.0.0.1:9257';
const browser=await chromium.launch({executablePath:process.env.BROWSER_EXECUTABLE || '/usr/bin/microsoft-edge',headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1440,height:1050}});page.setDefaultTimeout(12000);
const errors=[];page.on('pageerror',e=>errors.push(e.message));
await page.addInitScript(()=>{window.calls=[];window.body='Current rules\n';window.revision='v1';window.failSave=false;});
await page.route(base+'/',r=>r.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js';import App from '/scripts/fixtures/knowledge.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(App,{target:document.getElementById('app')});</script></body></html>`}));
await page.route('**/src/lib/api/rpc.ts',r=>r.fulfill({contentType:'text/javascript',body:`
 export const errText=e=>e.message;
 export const service=name=>async(method,...args)=>{
  window.calls.push({name,method,args});
  const path='/config/instructions/global.md';
  const doc=()=>({path,resolved:path,text:window.body,revision:window.revision});
  const diff=(before,after)=>({lines:[{op:'-',text:before},{op:'+',text:after}],added:1,removed:1,same:before===after,tooLong:false});
  if(method==='List')return {entries:[{path,name:'Shared instructions',kind:'instructions',description:'Shared source',shared:true,exists:true,agents:['claude','codex']}],warnings:[],vault:'/memory',source:{name:'global',source:path,sourceExists:true,targets:[{name:'Claude',path:'/claude/CLAUDE.md',readBy:['claude'],state:'in-sync',managed:true},{name:'Codex',path:'/codex/AGENTS.md',readBy:['codex'],state:'in-sync',managed:true},{name:'~/.config/opencode/AGENTS.md',path:'/opencode/AGENTS.md',readBy:['opencode'],state:'in-sync',managed:true},{name:'~/.gemini/config/GEMINI.md',path:'/gemini/config/GEMINI.md',readBy:['gemini'],state:'in-sync',managed:true,also:'Gemini also loads ~/.gemini/GEMINI.md.'}]},audit:['claude','codex'].map(agent=>({agent,mode:'default',files:[{path:agent==='claude'?'/claude/CLAUDE.md':'/codex/AGENTS.md',state:'expected',reason:'Personal instructions'}],notes:['Not verified in a running session']}))};
  if(method==='SyncStatus')return {scopes:['global'],checked:new Date().toISOString(),worker:'app',updated:0,errors:[]};
  if(method==='Open')return doc();
  if(method==='ReviewSave')return {diff:diff(window.body,args[2]),targets:[{path:'/codex/AGENTS.md',state:'in-sync',managed:true,diff:diff(window.body,args[2])}]};
  if(method==='Save'){if(window.failSave)throw new Error('The file changed since the preview; look again');window.body=args[2];window.revision+='x';return doc();}
  if(method==='History')return {entries:[{id:'old',captured:'2026-11-02T10:00:00Z',bytes:14}],limit:30,note:'Previous contents. The newest 30 backups are retained across all edited files.'};
  if(method==='HistoryVersion')return {...doc(),text:'Earlier rules\\n'};
  if(method==='InstructionVersions')return {claude:'2.1.316',codex:'0.166.0'};
  return null;
 };
`}));
try {
 await page.goto(base);const editor=page.getByRole('textbox',{name:'File contents'});await editor.waitFor();
 // Gemini's global target row says, in plain words, that agy also loads the old global rules file.
 await page.locator('.agent-target').filter({hasText:/opencode/i}).waitFor();
 const gemini=page.locator('.agent-target').filter({hasText:'Gemini'});await gemini.waitFor();
 assert.equal(await gemini.locator('.target-also').innerText(),'Gemini also loads ~/.gemini/GEMINI.md.');
 assert.equal(await page.locator('.target-also').count(),1,'only the Gemini row carries the note');
 await page.locator('.agent-status').screenshot({path:(process.env.KNOWLEDGE_REVIEW_DIR||'/tmp')+'/hivemind-knowledge-gemini-row.png'});
 await page.getByText('Compare Claude & Codex',{exact:false}).first().click();
 await page.getByRole('button',{name:'Check CLI versions',exact:true}).click();await page.getByText('2.1.316',{exact:true}).waitFor();
 assert.equal(await page.getByText('Expected to load',{exact:true}).count(),2);
 await editor.fill('Improved rules\n');await page.getByRole('button',{name:'Review changes',exact:true}).click();
 await page.getByRole('region',{name:'Review draft changes'}).waitFor();
 assert.equal((await page.evaluate(()=>window.calls.filter(c=>c.method==='Save'))).length,0);
 await page.getByRole('button',{name:'Save changes',exact:true}).click();
 await page.waitForFunction(()=>window.body==='Improved rules\n');
 await page.getByText('File history & restore',{exact:true}).click();
 await page.getByRole('button',{name:'Review version',exact:true}).click();
 await page.getByRole('button',{name:'Use version as draft',exact:true}).click();
 assert.equal(await page.evaluate(()=>window.body),'Improved rules\n');assert.equal(await editor.inputValue(),'Earlier rules\n');
 // External changes fail visibly and retain the restored draft.
 await page.evaluate(()=>window.failSave=true);await page.getByRole('button',{name:'Save changes',exact:true}).click();
 await page.getByText('The file changed since the preview; look again',{exact:false}).waitFor();assert.equal(await editor.inputValue(),'Earlier rules\n');
 await page.evaluate(()=>window.failSave=false);await page.getByRole('button',{name:'Save changes',exact:true}).click();await page.waitForFunction(()=>window.body==='Earlier rules\n');
 await page.getByRole('button',{name:'Add memory reference',exact:true}).click();assert.match(await editor.inputValue(),/main repository's existing memory index/);
 // Repeating the action preserves the draft without duplicating the protocol.
 await page.getByRole('button',{name:'Add memory reference',exact:true}).click();assert.equal((await editor.inputValue()).split('<!-- hivemind:memory-protocol -->').length,2);
 await page.screenshot({path:'/tmp/hivemind-knowledge-audit.png',fullPage:true});
 await page.setViewportSize({width:375,height:812});assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),375);
 await page.screenshot({path:'/tmp/hivemind-knowledge-mobile.png',fullPage:true});
 assert.deepEqual(errors,[]);console.log('Knowledge audit, review, restore, conflict and memory browser checks passed.');
}finally{await browser.close();}
