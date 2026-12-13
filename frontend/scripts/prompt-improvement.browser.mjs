// Actual saved prompt editor and command palette. All RPC replies are synthetic;
// no provider process, saved prompt, session or user configuration is touched.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const out=process.env.PROMPT_IMPROVEMENT_REVIEW_DIR||'/tmp/hivemind-prompt-improvement';
await fs.mkdir(out,{recursive:true});
const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});
await server.listen();const base=`http://127.0.0.1:${server.httpServer.address().port}`;
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1200,height:1000}});page.setDefaultTimeout(12000);
const original='Keep this prefix. Review {{area=parser}}. Never publish. Keep this suffix.';
const passage='Review {{area=parser}}. Never publish.';
const improved='Never publish. Carefully review {{area=parser}}.';
const edited='Never publish. Review {{area=parser}} with care.';
let build={directory:'/fixture/source',phase:'',log:'',error:'',canRestart:true};
let calls=[],jobs=new Map(),seq=0,errors=[],failStart=false,failPoll=false,cancelFails=false;
page.on('pageerror',e=>errors.push(e.message));
await page.route(base+'/',r=>r.fulfill({contentType:'text/html',body:`<html><head><meta name="viewport" content="width=device-width, initial-scale=1"></head><body><main tabindex="-1"><button id="open">Open fixture prompt</button></main><div id="app"></div><div id="palette"></div><div id="rebuild"></div><div id="updates"></div><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js';import PromptEditor from '/src/lib/PromptEditor.svelte';import Palette from '/src/lib/Palette.svelte';import Rebuild from '/src/lib/Rebuild.svelte';import About from '/src/lib/About.svelte';import {nav} from '/src/lib/nav.svelte.ts';import '/src/styles/tokens.css';import '/src/app.css';mount(PromptEditor,{target:document.getElementById('app')});mount(Palette,{target:document.getElementById('palette'),props:{now:Date.now()}});mount(Rebuild,{target:document.getElementById('rebuild')});mount(About,{target:document.getElementById('updates')});window.openFixtureRebuild=()=>nav.rebuild=true;window.closeFixturePrompt=()=>nav.promptEditor=null;document.querySelector('#open').onclick=()=>nav.promptEditor={id:'',text:${JSON.stringify(original)}};</script></body></html>`}));
await page.route('**/wails/custom.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
await page.route('**/wails/runtime',async route=>{
 const body=route.request().postDataJSON(),method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.',''),args=body.args?.args??[];calls.push({method,args});let result=null;
 const reject=async message=>route.fulfill({status:422,contentType:'application/json',body:JSON.stringify({message})});
 switch(method){
 case 'DeveloperService.Status':result=build;break;
 case 'DeveloperService.Source':result={saved:'',detected:'/fixture/source',resolved:'/fixture/source',executable:'/fixture/app',problem:''};break;
 case 'DeveloperService.Build':build={...build,phase:'building',log:'Fixture build output'};break;
 case 'UpdateService.Status':result={version:'v0.14.0',latest:'v0.15.0',installed:'v0.15.0',phase:'ready',pendingRestart:true,canRestart:true,received:0,total:0};break;
 case 'UpdateService.CheckBackground':break;
 case 'PromptService.Editor':result='fixture editor';break;
 case 'PromptService.List':result={prompts:[],exists:true,dir:'/fixture/prompts'};break;
 case 'HiveService.Route':result={candidates:[{agent:'claude',name:'Claude Code',tierName:'room'},{agent:'codex',name:'Codex',tierName:'unavailable'}]};break;
 case 'OverviewService.Get':result={agents:[{id:'claude',name:'Claude Code',found:true,probed:true,windows:[{name:'5h',label:'5h',state:'stale',usedPct:42,observedAt:new Date(Date.now()-300000).toISOString()}]}]};break;
 case 'ModelService.Choices':result={current:{model:'fixture-model'},models:[{name:'fixture-model'}]};break;
 case 'PromptImprovementService.Start':{
  if(failStart)return reject('Fixture provider unavailable');const q=args[0];result={id:String(++seq),status:'running',agent:q.agent,model:q.model,original:q.text,text:'',started:new Date().toISOString()};jobs.set(result.id,result);break;
 }
 case 'PromptImprovementService.Get':if(failPoll)return reject('Fixture status read failed');result=jobs.get(args[0]);break;
 case 'PromptImprovementService.Cancel':if(cancelFails)return reject('Fixture cancellation failed');jobs.get(args[0]).status='cancelled';break;
 case 'PromptImprovementService.Forget':jobs.delete(args[0]);break;
 case 'PromptImprovementService.Review':{
  const [,before,after]=args;const tokens=s=>(s.match(/(?:\\|\$)?\{\{[^{}]*\}\}/g)||[]).sort();result={original:before,text:after,errors:JSON.stringify(tokens(before))===JSON.stringify(tokens(after))?[]:['template placeholders changed: preserve every exact name and default'],diff:{same:before===after,tooLong:false,added:1,removed:1,lines:[{op:'-',text:before},{op:'+',text:after}]}};break;
 }
 case 'SettingsService.All':result={values:{},problems:[],path:'/fixture/config.toml'};break;
 case 'SettingsService.Schema':result=[];break;
 case 'SettingsService.Focus':break;
 case 'SessionsService.LiveDiscovery':result={error:'',stale:false,observedAt:new Date().toISOString(),limited:[]};break;
 case 'SessionsService.UnlinkedTerminals':case 'InboxService.Get':case 'ConflictService.Find':case 'TaskService.List':case 'HiveService.List':case 'SessionsService.ProjectFavourites':case 'TerminalService.List':case 'BrainService.Search':result=[];break;
 case 'BoardService.Get':result={items:[],paused:true};break;
 case 'UserConfigService.Get':result={keys:{},path:'/fixture/config.toml'};break;
 case 'PromptService.Save':result=args[0];break;
 default:throw new Error('Unexpected fixture RPC: '+method);
 }
 await route.fulfill({contentType:'application/json',body:JSON.stringify(result)});
});
const input=page.getByRole('textbox',{name:'Saved prompt text',exact:true});
const proposed=page.getByRole('textbox',{name:'Proposed wording',exact:true});
const generate=()=>page.getByRole('button',{name:/^Generate (wording|again)/});
async function select(text){await input.evaluate((el,text)=>{const a=el.value.indexOf(text);if(a<0)throw new Error('fixture passage missing');el.focus();el.setSelectionRange(a,a+text.length);el.dispatchEvent(new Event('select',{bubbles:true}));},text);}
async function review(){await page.getByRole('button',{name:'Review wording diff',exact:true}).click();await page.getByRole('heading',{name:'Review changes to the selected passage',exact:true}).waitFor();}
async function ready(text=improved){const j=jobs.get(String(seq));j.status='ready';j.text=text;await page.getByText('Ready for editing and review',{exact:false}).waitFor();}
try{
 await page.goto(base+'/');await page.getByRole('button',{name:'Open fixture prompt'}).click();await input.waitFor();await page.getByRole('textbox',{name:'Name',exact:true}).fill('Fixture review prompt');assert(await page.getByRole('button',{name:/^Save /}).isEnabled());
 await page.getByRole('button',{name:'Improve wording',exact:true}).click();await page.getByText('Select the prompt text to improve first.',{exact:true}).waitFor();
 await select('area=parser');await page.getByRole('button',{name:'Improve wording',exact:true}).click();await page.getByText('Select the whole placeholder or expression, including its braces and prefix.',{exact:true}).waitFor();
 await select(passage);await page.keyboard.press('Control+k');
 await page.getByPlaceholder('Run a command…').fill('Improve selected prompt wording');await page.getByRole('button',{name:/Improve selected prompt wording/}).waitFor();await page.keyboard.press('Enter');
 await page.getByRole('textbox',{name:'Wording request',exact:true}).waitFor();assert(await page.getByRole('textbox',{name:'Wording request',exact:true}).evaluate(el=>el===document.activeElement));
 assert.equal(calls.filter(c=>c.method==='PromptImprovementService.Start').length,0);
 await page.getByRole('textbox',{name:'Wording request',exact:true}).press('End');await page.keyboard.type(': keep every constraint');assert(await page.getByPlaceholder('Run a command…').isHidden());
 await page.getByRole('combobox',{name:'Wording agent'}).click();await page.getByRole('option',{name:'Claude Code',exact:true}).click();await page.getByRole('combobox',{name:'Wording model'}).click();await page.getByRole('option',{name:'fixture-model',exact:true}).click();
 await page.getByText(/Stale reading · last observed 42% used · observed/).waitFor();
 await generate().focus();await page.keyboard.press('Enter');await page.getByRole('button',{name:'Cancel generation',exact:true}).waitFor();
 assert.equal(calls.find(c=>c.method==='PromptImprovementService.Start').args[0].text,passage);assert.equal(await input.inputValue(),original);
 assert(await page.getByRole('button',{name:/^Save /}).isDisabled());assert(await page.getByRole('button',{name:'Restart now',exact:true}).isDisabled());
 await page.evaluate(()=>window.openFixtureRebuild());const rebuild=page.getByRole('dialog',{name:'Rebuild & reload',exact:true});await rebuild.getByRole('heading',{name:'Building your changes',exact:true}).waitFor();assert.equal(calls.filter(c=>c.method==='DeveloperService.Build').length,1,'open prompt permits compilation');build={...build,phase:'ready',log:'Fixture build complete'};await rebuild.getByRole('heading',{name:'Restart paused',exact:true}).waitFor();assert(await rebuild.getByRole('button',{name:'Reload now',exact:true}).isDisabled());await page.waitForTimeout(4500);assert(!calls.some(c=>c.method==='DeveloperService.Restart'||c.method==='UpdateService.Restart'));
 await rebuild.getByRole('button',{name:'Review prompt draft',exact:true}).focus();await page.keyboard.press('Enter');await rebuild.waitFor({state:'hidden'});await page.waitForFunction(()=>document.activeElement?.hasAttribute('data-prompt-draft'));assert.equal(await input.inputValue(),original);assert(await page.getByRole('button',{name:'Cancel generation',exact:true}).isVisible());
 await proposed.fill(edited);await ready();
 await page.getByText('You edited the proposal during generation.',{exact:false}).waitFor();assert.equal(await proposed.inputValue(),edited);
 await page.getByRole('button',{name:'Use generated wording in proposal',exact:true}).click();assert.equal(await proposed.inputValue(),improved);
 await proposed.fill('Never publish. Review {{area=changed}}.');await review();await page.getByText('template placeholders changed:',{exact:false}).waitFor();assert(await page.getByRole('button',{name:'Apply to draft only'}).isDisabled());
 await proposed.fill(improved);await review();assert(await page.getByRole('button',{name:'Apply to draft only'}).isDisabled());
 await page.getByRole('checkbox',{name:'I checked the intent and every constraint.'}).check();await page.screenshot({path:`${out}/review-wide.png`,fullPage:true});
 await page.getByRole('button',{name:'Apply to draft only'}).click();const after=original.replace(passage,improved);assert.equal(await input.inputValue(),after);
 assert(!calls.some(c=>c.method==='PromptService.Save'||/^TerminalService\.(Send|Paste|Open|Place)/.test(c.method)));
 await page.getByRole('button',{name:'Undo wording change'}).click();assert.equal(await input.inputValue(),original);
 await review();await page.getByRole('checkbox',{name:'I checked the intent and every constraint.'}).check();await page.getByRole('button',{name:'Apply to draft only'}).click();await input.fill(after+' New restriction.');await page.getByRole('button',{name:'Undo wording change'}).click();await page.getByText('Undo is held to protect your newer edits',{exact:false}).waitFor();assert.equal(await input.inputValue(),after+' New restriction.');
 await select(improved);await page.getByRole('button',{name:'Use current selection as comparison base'}).click();await generate().click();await page.getByRole('button',{name:'Cancel generation',exact:true}).waitFor();
 cancelFails=true;await page.getByRole('button',{name:'Cancel generation',exact:true}).click();await page.getByText('Fixture cancellation failed',{exact:false}).waitFor();assert(await page.getByRole('button',{name:'Cancel generation',exact:true}).isVisible());cancelFails=false;
 await page.getByRole('button',{name:'Cancel generation',exact:true}).click();await page.getByText('Generation cancelled. Original and edited proposal are preserved.',{exact:true}).waitFor();
 failStart=true;await generate().click();await page.getByText('Fixture provider unavailable',{exact:false}).waitFor();assert.equal(await input.inputValue(),after+' New restriction.');failStart=false;
 await generate().click();await page.getByRole('button',{name:'Cancel generation',exact:true}).waitFor();failPoll=true;await page.getByRole('button',{name:'Refresh generation',exact:true}).click();await page.getByText('The proposal is preserved; refresh to retry.',{exact:false}).waitFor();failPoll=false;
 await input.fill(after+' New restriction. Keep newer edits.');await ready();assert(await page.getByRole('button',{name:'Review wording diff',exact:true}).isDisabled());
 await select(improved);await page.getByRole('button',{name:'Use current selection as comparison base'}).click();await proposed.fill(edited);await review();
 await page.setViewportSize({width:390,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));await page.getByRole('heading',{name:'Improve selected wording',exact:true}).scrollIntoViewIfNeeded();await page.screenshot({path:`${out}/panel-narrow160.png`,fullPage:true});assert(await page.getByRole('heading',{name:'Improve selected wording',exact:true}).evaluate(el=>el.getBoundingClientRect().width>150));await page.getByRole('heading',{name:'Review changes to the selected passage',exact:true}).scrollIntoViewIfNeeded();await page.screenshot({path:`${out}/review-narrow160.png`,fullPage:true});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
 assert(await page.getByRole('textbox',{name:'Proposed wording'}).evaluate(el=>el.getBoundingClientRect().right<=innerWidth+1));
 await page.getByRole('button',{name:'Hide wording panel'}).click();assert(await page.getByRole('button',{name:'Improve wording',exact:true}).evaluate(el=>el===document.activeElement));
 await page.keyboard.press('Escape');await page.getByRole('dialog',{name:'Save as prompt'}).waitFor({state:'hidden'});await page.waitForFunction(()=>document.activeElement?.id==='open');assert(await page.getByRole('button',{name:'Restart now',exact:true}).isEnabled());
 await page.getByRole('button',{name:'Open fixture prompt'}).click();await page.getByRole('button',{name:'Select all prompt text'}).click();await page.getByRole('button',{name:'Improve wording',exact:true}).click();await page.getByRole('combobox',{name:'Wording agent'}).click();await page.getByRole('option',{name:'Claude Code',exact:true}).click();await page.getByRole('combobox',{name:'Wording model'}).click();await page.getByRole('option',{name:'fixture-model',exact:true}).click();await generate().click();await page.getByRole('button',{name:'Cancel generation',exact:true}).waitFor();const abandoned=String(seq);await page.evaluate(()=>window.closeFixturePrompt());
 for(let i=0;i<100&&jobs.has(abandoned);i++)await page.waitForTimeout(20);
 assert(!jobs.has(abandoned),'unmount cancels and forgets its running proposal');assert(await page.getByRole('button',{name:'Restart now',exact:true}).isEnabled());assert(calls.some(c=>c.method==='PromptImprovementService.Cancel'&&c.args[0]===abandoned));
 assert(!calls.some(c=>c.method==='PromptService.Save'||/^TerminalService\.(Send|Paste|Open|Place)/.test(c.method)));assert.deepEqual(errors,[]);
 console.log('PASS selected-only generation, keyboard command, explicit model/quota, draft apply/undo, placeholders, concurrent edits, failure/cancel/retry, stale comparison, narrow160, focus, no save/submit '+out);
}catch(e){await page.screenshot({path:`${out}/failure.png`,fullPage:true});console.error(errors);throw e;}finally{await browser.close();await server.close();}
