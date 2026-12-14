// Real merged Sessions components with synthetic RPC, no live agent sessions.
import assert from 'node:assert/strict';import fs from 'node:fs/promises';import {fileURLToPath} from 'node:url';import {createServer} from 'vite';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');const out=process.env.SESSIONS_REVIEW_DIR||'/tmp/sessions-hub';await fs.mkdir(out,{recursive:true});
const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});await server.listen();const base=`http://127.0.0.1:${server.httpServer.address().port}`;
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||undefined,headless:true,args:['--no-sandbox']}),page=await browser.newPage({viewport:{width:1600,height:1000},reducedMotion:'reduce'});page.setDefaultTimeout(12000);const errors=[],calls=[];page.on('pageerror',e=>errors.push(e.message));let failActivity=false, failAround=false, failWriters=false, deferDetails=false;const pendingDetails=[];let delayFavouriteList=false,deferNextList=false,pendingFavouriteList=null;
const at='2026-11-04T11:50:00Z',row={agent:'claude',id:'one',project:'/fixture/project',title:'Review the new navigation',first:at,last:at,prompts:2},command={kind:'c',agent:'claude',key:'check',session:'one',dir:'/fixture/project',at,text:'go test ./internal/example',tool:'Bash',exit:0};
// A Gemini timeline's note on the tool steps it leaves out.
const timelineNote='Only prompts and replies are shown for Gemini conversations: 2 other steps (tool calls, their output, and steps Hivemind does not read) are not in this timeline.';
const write={...command,kind:"w",key:"write",text:"/fixture/project/frontend/src/Navigation.svelte",tool:"Edit"};
await page.route(base+'/',r=>r.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import{mount}from'/node_modules/.vite/deps/svelte.js';import Fixture from '/scripts/fixtures/sessions-hub.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(Fixture,{target:document.getElementById('app')});</script></body></html>`}));
await page.route('**/wails/custom.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
await page.route('**/src/lib/api/rpc.ts*',r=>r.fulfill({contentType:'text/javascript',body:`export const errText=e=>e.message;export const service=name=>async(method,...args)=>{const r=await fetch('/fixture-rpc',{method:'POST',body:JSON.stringify({name,method,args})});const v=await r.json();if(!r.ok)throw Error(v.error);return v;};`}));
await page.route('**/fixture-rpc',async r=>{const{name,method,args}=r.request().postDataJSON();calls.push({name,method,args});let value=null,status=200;try{switch(name+'.'+method){
 case'TakeoverService.Prepare':
  if(args[2]==='gemini')throw Error('Fixture cannot prepare handoff');
  value={from:args[0],session:args[1],to:args[2],text:'Review this handoff first',dir:row.project,path:'/fixture/draft.md'};break;
 case'UserConfigService.Get':value={keys:{},path:'/fixture/config'};break;
 case'SessionsService.Favourite':if(delayFavouriteList)deferNextList=true;value=null;break;
 case'SessionsService.List':case'SessionsService.ListProject':if(deferNextList){deferNextList=false;pendingFavouriteList={route:r,args};return;}value=args[2]==='/fixture/other'?[{...row,id:'two',project:'/fixture/other',title:'Different project session'}]:[row,{...row,id:'ses_fixture123',agent:'opencode',title:'Read the project layout'},...['Refine the memory map','Investigate a failed build','Review terminal shortcuts','Plan the next release'].map((title,i)=>({...row,id:'history-'+i,title,agent:i%2?'codex':'claude',prompts:12+i,last:'2026-11-03T10:00:00Z'}))];if(args[0])value=value.filter(row=>row.agent===args[0]);break;
 case'SessionsService.SearchContent':value=[{agent:'claude',session:args[3]==='/fixture/other'?'two':'one',project:args[3]||row.project,title:args[3]==='/fixture/other'?'Different project session':row.title,at,text:'Check navigation keyboard paths',kind:'prompt'}];break;
 case'SessionsService.Get':if(args[0]==='opencode'){value={...row,agent:'opencode',id:args[1],title:'Read the project layout',promptList:[{at,text:'Explain this package'}],answerList:[],resume:'opencode --session ses_fixture123'};break;}if(deferDetails){pendingDetails.push({route:r,args});return;}value={...row,id:args[1],title:args[1]==='two'?'Different project session':row.title,promptList:[{at,text:'Check navigation keyboard paths'}],answerList:[],resume:'claude -r one'};break;
 case'SessionsService.Timeline':value={rows:[{at,kind:'prompt',text:'Check navigation keyboard paths'}],dropped:0,note:timelineNote};break;
 case'SessionsService.Files':case'SessionsService.Directories':value=[];break;
 case'SessionsService.Writers':if(failWriters)throw Error('fixture writers read failed');value=[];break;
 case'CommandsService.Search':if(failAround&&args[0].session)throw Error('fixture surrounding read failed');if(failActivity)throw Error('fixture activity read failed');value={rows:[command,write],counts:{total:1,failed:0,blocked:0,risky:0,writes:1},patterns:[],own:false};break;
 default:if(/Save|Create|Apply|Launch|Delete|Set|Resume/.test(method))throw Error('Unexpected mutation '+name+'.'+method);
 }}catch(e){status=500;value={error:e.message};}await r.fulfill({status,contentType:'application/json',body:JSON.stringify(value)});});
const tabs=()=>page.getByRole('tablist',{name:'Sessions sections'});async function choose(name){await tabs().getByRole('tab',{name,exact:true}).click();}
try{
 await page.goto(base+'/');await page.getByLabel('Fixture ready').filter({hasText:'true'}).waitFor();await page.getByText(row.title,{exact:true}).first().waitFor();const ocRow=page.locator('[data-key="opencode/ses_fixture123"]');
 await ocRow.waitFor();
 await page.getByRole('button',{name:'opencode',exact:true}).first().click();
 await ocRow.waitFor();await page.locator('[data-key="claude/one"]').waitFor({state:'detached'});
 await page.getByText('Explain this package',{exact:true}).waitFor({timeout:3000});
 for(const width of [1600,420]){
   await page.setViewportSize({width,height:960});await ocRow.waitFor();
   assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'no horizontal overflow at '+width);
   await page.screenshot({path:out+'/opencode-'+width+'.png'});
 }
 await page.setViewportSize({width:1600,height:1000});
 await page.getByRole('button',{name:'All',exact:true}).first().click();await page.locator('[data-key="claude/one"]').waitFor();
 await page.locator('[data-key="claude/one"]').click();
 const input=page.getByPlaceholder('Search conversations… fuzzy, \'exact, ^prefix, !not');await input.fill('navigation');await page.getByRole('button',{name:'Answers',exact:true}).click();await page.waitForFunction(()=>document.querySelector('.list li button')?.textContent?.includes('Check navigation'));
 const title=await page.locator('.view-header h2').boundingBox(),scope=await page.getByRole('button',{name:/Choose project scope/}).boundingBox();
 assert(scope.x>title.x+title.width&&scope.y<title.y+title.height,'Sessions shows project scope beside its title');
 assert((await input.boundingBox()).y<230,'search starts near the top');
 const chooser=page.getByRole('combobox',{name:'Continue with',exact:true});
 await chooser.waitFor();
 await page.screenshot({path:out+'/conversations-desktop.png'});
 await page.locator('.preview .actions button').first().focus();await page.keyboard.press('c');
 assert(await chooser.evaluate(el=>el===document.activeElement),'c focuses the handoff chooser');
 await page.keyboard.press('Enter');await page.getByRole('option',{name:'Codex',exact:true}).waitFor();
 assert.equal(await page.getByRole('option',{name:'Claude Code',exact:true}).count(),0,'cannot hand off to self');
 await page.keyboard.press('Escape');
 assert(await chooser.evaluate(el=>el===document.activeElement),'Escape restores focus without creating a draft');
 assert(!calls.some(c=>c.name==='TakeoverService'));
 await chooser.press('Enter');await page.keyboard.type('codex');await page.keyboard.press('Enter');
 await page.getByText('Review this handoff first',{exact:true}).waitFor();
 assert.deepEqual(calls.filter(c=>c.name==='TakeoverService').map(c=>[c.method,...c.args]),[['Prepare','claude','one','codex']]);
 await page.getByRole('button',{name:'Cancel',exact:true}).click();
 await page.waitForFunction(()=>document.activeElement?.getAttribute('aria-label')==='Continue with');
 await chooser.press('Enter');await page.keyboard.type('gemini');await page.keyboard.press('Enter');
 await page.getByRole('alert').filter({hasText:'Fixture cannot prepare handoff'}).waitFor();
 await page.waitForFunction(()=>document.activeElement?.getAttribute('aria-label')==='Continue with');
 assert(calls.filter(c=>c.name==='TakeoverService').every(c=>c.method==='Prepare'),'browsing never sends a handoff');
 await page.setViewportSize({width:3408,height:1380});
 await page.getByRole('button',{name:'Continue with Codex'}).waitFor();
 assert.equal(await chooser.count(),0,'wide reading panels expose the handoff choices directly');
 await page.setViewportSize({width:1600,height:1000});await chooser.waitFor();
 await tabs().getByRole('tab',{name:'Conversations',exact:true}).focus();await page.keyboard.press(']');await page.getByRole('button',{name:command.text,exact:false}).first().waitFor();assert.equal(await tabs().getByRole('tab',{name:'All activity',exact:true}).getAttribute('aria-selected'),'true');
 await choose('Conversations');assert.equal(await input.inputValue(),'navigation');assert.equal(await page.getByRole('button',{name:'Answers',exact:true}).getAttribute('aria-pressed'),'true');
 await page.getByRole('button',{name:'Fixture activity shortcut'}).click();await page.getByRole('button',{name:command.text,exact:false}).first().click();await page.getByRole('button',{name:'In its session',exact:false}).click();await tabs().getByRole('tab',{name:'Conversations',exact:true}).waitFor();assert.equal(await tabs().getByRole('tab',{name:'Conversations',exact:true}).getAttribute('aria-selected'),'true');assert.equal(await page.getByRole('tab',{name:'Timeline',exact:true}).getAttribute('aria-selected'),'true');await page.getByRole('status').filter({hasText:timelineNote}).waitFor({timeout:4000});await page.getByRole('status').filter({hasText:timelineNote}).locator('xpath=..').screenshot({path:out+'/timeline-note.png'});
 await choose('All activity');failAround=true;await page.getByRole('button',{name:command.text,exact:false}).first().click();await page.getByText('fixture surrounding read failed',{exact:false}).waitFor();assert.equal(await page.getByText('Nothing else happened in this session.',{exact:true}).count(),0);failAround=false;await page.getByRole('button',{name:'Retry surrounding activity',exact:true}).click();await page.locator('.around').first().waitFor();failWriters=true;await page.locator('.list button').filter({hasText:'Navigation.svelte'}).first().click();await page.getByText('fixture writers read failed',{exact:false}).waitFor();failWriters=false;await page.getByRole('button',{name:'Retry file writers',exact:true}).click();await page.getByRole('alert',{name:'Could not load file writers'}).waitFor({state:'detached'});await page.screenshot({path:out+'/activity-desktop.png'});await choose('Conversations');failActivity=true;await choose('All activity');await page.getByText('fixture activity read failed',{exact:false}).waitFor();assert.equal(await page.getByText('No activity in this period',{exact:true}).count(),0);
 failActivity=false;await choose('Conversations');await choose('All activity');await page.getByRole('button',{name:command.text,exact:false}).first().waitFor();
 await page.getByRole('button',{name:'Fixture change project'}).click();await choose('Conversations');await page.locator('.list li button').filter({hasText:'Different project session'}).waitFor();assert.equal(await page.locator('.detail .title').count(),0,'old-project detail must not survive a scope change while Conversations was unmounted');await page.locator('.list li button').first().click();await page.locator('.detail .title').filter({hasText:'Different project session'}).waitFor();
 for(const scale of [1,1.6]){await page.setViewportSize({width:390,height:844});await page.evaluate(s=>document.documentElement.style.setProperty('--ui-scale',String(s)),scale);for(const name of ['Conversations','All activity']){await choose(name);await (name==='Conversations'?page.locator('.list li button').filter({hasText:'Check navigation'}):page.getByRole('button',{name:command.text,exact:false}).first()).waitFor();await page.screenshot({path:out+`/${name}-${scale}.png`,fullPage:true});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'narrow overflow '+name);if(name==='Conversations'){await page.getByRole('tab',{name:'Timeline',exact:true}).scrollIntoViewIfNeeded();assert(await page.getByRole('tab',{name:'Timeline',exact:true}).isVisible());await page.screenshot({path:out+`/detail-${scale}.png`});}}}
 await page.setViewportSize({width:1600,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1'));await choose('Conversations');deferDetails=true;
 for(const id of ['one','history-0','one']){const expected=pendingDetails.length+1;await page.evaluate(async id=>{const {nav}=await import('/src/lib/nav.svelte.ts');nav.session={agent:'claude',id};},id);for(let n=0;n<100&&pendingDetails.length<expected;n++)await page.waitForTimeout(20);}
 assert.equal(pendingDetails.length,3,'three pending A→B→A reads');const last=pendingDetails.pop();await last.route.fulfill({contentType:'application/json',body:JSON.stringify({...row,title:'Newest session read',promptList:[{at,text:'Complete prompt\n'.repeat(50)+'END OF LONG PROMPT'}],answerList:[],resume:'claude -r one'})});await page.locator('.detail .title').filter({hasText:'Newest session read'}).waitFor();for(const old of pendingDetails)await old.route.fulfill({contentType:'application/json',body:JSON.stringify({...row,title:'Obsolete session read',promptList:[],answerList:[]})});deferDetails=false;await page.waitForTimeout(150);assert.equal(await page.locator('.detail .title').innerText(),'Newest session read');await page.getByRole('tab',{name:'Prompts 1',exact:true}).click();await page.getByText('END OF LONG PROMPT',{exact:false}).waitFor();assert.equal(await page.locator('.pt').evaluate(e=>e.scrollHeight<=e.clientHeight+1),true,'long prompts remain fully readable');
 // A favourite's follow-up list read can finish after another project/filter.
 // Its old rows must not replace the new scope or pull focus off the search.
 for(const change of ['project','agent']){
  await page.evaluate(async()=>{const{nav}=await import('/src/lib/nav.svelte.ts');const{project}=await import('/src/lib/project.svelte.ts');nav.sessionFilters.query='';nav.sessionFilters.agent='';project.dir='/fixture/project';});
  await page.locator('.list [data-key="claude/one"]').waitFor();delayFavouriteList=true;pendingFavouriteList=null;
  await page.locator('.list [data-key="claude/one"]').focus();await page.keyboard.press('f');
  for(let n=0;n<100&&!pendingFavouriteList;n++)await page.waitForTimeout(20);
  assert(pendingFavouriteList,'favourite refresh held for '+change);assert.deepEqual(pendingFavouriteList.args,['',300,'/fixture/project']);delayFavouriteList=false;
  if(change==='project'){await page.getByRole('button',{name:'Fixture change project'}).click();await page.locator('.list [data-key="claude/two"]').waitFor();}
  else{await page.getByRole('button',{name:'Codex',exact:true}).first().click();await page.locator('.list [data-key="codex/history-1"]').waitFor();await page.locator('.list [data-key="claude/one"]').waitFor({state:'detached'});}
  await input.focus();const before=await page.locator('.list [data-item]').allTextContents();
  await pendingFavouriteList.route.fulfill({contentType:'application/json',body:JSON.stringify([{...row,fav:true,title:'Obsolete favourite refresh'}])});pendingFavouriteList=null;await page.waitForTimeout(150);
  assert.deepEqual(await page.locator('.list [data-item]').allTextContents(),before,'late favourite rows cannot overwrite '+change);
  assert(await input.evaluate(e=>e===document.activeElement),'late favourite does not steal focus after '+change);
  assert.equal(await page.getByText('Obsolete favourite refresh',{exact:true}).count(),0);
 }
 assert.deepEqual(errors,[]);assert(calls.some(c=>c.method==='SearchContent'&&c.args[4]==='answers'));console.log('PASS Sessions hub tabs, preserved search, activity→session timeline, read failure, A→B→A details, stale favourite refresh, keyboard sections and390px/160%');
}catch(e){await page.screenshot({path:out+'/failure.png',fullPage:true});await fs.writeFile(out+'/failure.txt',(await page.locator('body').innerText())+'\n'+JSON.stringify(calls.slice(-12)));throw e;}finally{await browser.close();await server.close();}
