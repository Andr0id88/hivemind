// Actual renderer/components; synthetic settings, no terminals or agents.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const base=process.env.HIVE_TEST_URL||'http://127.0.0.1:19273';
const output=process.env.HIVE_REVIEW_DIR||'/tmp/hivemind-live-hive';
await fs.mkdir(output,{recursive:true});
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1280,height:900}}),errors=[];
page.on('pageerror',e=>errors.push(e.message));
let scale=1;
const defs=[
 {key:'terminal.background',group:'Terminals',label:'Background',kind:'enum',default:'live',toml:'',choices:[{value:'live',label:'Live hive'},{value:'none',label:'None'}]},
 {key:'terminal.motion',group:'Terminals',label:'Background animation',kind:'enum',default:'calm',toml:'',choices:[{value:'off',label:'Off'},{value:'calm',label:'Calm'},{value:'normal',label:'Normal'},{value:'lively',label:'Lively'}]},
 ...[['hive_logo','Hivemind logo'],['hive_names','Project names on nodes'],['hive_heartbeat','Idle heartbeat']].map(([key,label])=>({key:'terminal.'+key,group:'Terminals',label,kind:'bool',default:true,toml:''})),
];
await page.route('**/wails/custom.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
await page.route('**/wails/runtime',async route=>{
 const body=route.request().postDataJSON(),method=(body.args?.methodName||'').split('/services.').at(-1);let result=null;
 switch(method){
  case 'SettingsService.All':result={values:Object.fromEntries(Object.entries({'startup.view':'settings','sidebar.mode':'rail','ui.scale':scale,'terminal.hive_wordmark_swap':true,'terminal.background':'live'}).map(([k,value])=>[k,{value,source:'ui'}])),problems:[],path:'/fixture/config.toml'};break;
  case 'SettingsService.Schema':result=defs;break;
  case 'UserConfigService.Get':result={keys:{},path:'/fixture/config.toml'};break;
  case 'OverviewService.Get':case 'OverviewService.GetProject':result={agents:[],daily:[],recent:[],tapEnabled:false,generatedAt:new Date().toISOString()};break;
  case 'InboxService.Get':case 'SessionsService.Directories':case 'SessionsService.ProjectFavourites':case 'TerminalService.List':case 'ConflictService.Find':case 'TaskService.List':result=[];break;
  case 'BoardService.Get':result={items:[],started:false,concurrency:2};break;
  case 'RecoveryService.State':result={revision:'fixture',items:[],ui:{tabs:[]},decided:true};break;
  case 'RecoveryService.Current':result={tabs:[],ui:{tabs:[]}};break;
 }
 await route.fulfill({contentType:'application/json',body:JSON.stringify(result)});
});
await page.route(base+'/wordmark-fixture',r=>r.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js';import App from '/scripts/fixtures/live-hive.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(App,{target:document.getElementById('app')});</script></body></html>`}));
const scene=()=>page.locator('canvas.scene');
const pixels=()=>scene().evaluate(el=>el.toDataURL());
try{
 await page.clock.install();await page.goto(base+'/wordmark-fixture');
 await page.waitForFunction(()=>{const c=document.querySelector('canvas.scene');return c?.width>300&&c.getContext('2d').getImageData(0,0,c.width,c.height).data.some(v=>v>0);});
 await page.clock.runFor(500);const original=await pixels();
 await page.clock.runFor(18000);assert.equal(await pixels(),original,'legacy enabled option cannot swap the original lettering');
 await page.screenshot({path:output+'/hivemind-normal.png'});
 await page.evaluate(()=>window.liveHiveFixture.level('off'));await page.clock.runFor(500);const off=await pixels();await page.clock.runFor(18000);assert.equal(await pixels(),off,'animation Off stays still');
 await page.evaluate(()=>{window.liveHiveFixture.level('lively');document.documentElement.dataset.motion='reduce';});await page.clock.runFor(500);const reduced=await pixels();await page.clock.runFor(18000);assert.equal(await pixels(),reduced,'reduced motion stays still');
 await page.evaluate(()=>window.liveHiveFixture.logo(false));await page.clock.runFor(500);assert.notEqual(await pixels(),reduced,'existing logo control still changes rendered scene');
 await page.evaluate(()=>window.liveHiveFixture.logo(true));await page.clock.runFor(500);assert.equal(await pixels(),reduced,'restoring logo restores original lettering');
 await page.setViewportSize({width:390,height:844});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));await page.clock.runFor(500);await page.screenshot({path:output+'/hivemind-narrow-reduced.png'});
 for(const [name,width,s]of[['settings-desktop',1280,1],['settings-narrow-large',390,1.6]]){
  scale=s;await page.setViewportSize({width,height:900});await page.goto(base+'/');
  await page.getByRole('navigation',{name:'Setting groups'}).getByRole('button',{name:'Terminals',exact:true}).click();
  await page.getByText('Hivemind logo',{exact:true}).waitFor();assert.equal(await page.getByText(/VIBEMIND/).count(),0);
  for(const label of['Background animation','Project names on nodes','Idle heartbeat'])await page.getByText(label,{exact:true}).waitFor();
  const rows=page.getByRole('region',{name:'Terminals'}); // section has an accessible name
  assert.equal(await rows.evaluate(el=>el.scrollWidth>el.clientWidth+1),false,'Settings rows fit');
  await rows.scrollIntoViewIfNeeded();await page.screenshot({path:output+'/'+name+'.png'});
 }
 assert.deepEqual(errors,[]);console.log('PASS: original live wordmark, old enabled option, Off/reduced motion, logo controls, rendered Settings normal/narrow160%.');
}finally{await browser.close();}
